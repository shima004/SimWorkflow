package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"slices"
	"strings"

	"simworkflow/internal/argo"
	"simworkflow/internal/artifacts"
	"simworkflow/internal/config"
	"simworkflow/internal/storage"
)

func runDelete(ctx context.Context, args []string, c config.Config, out, errOut io.Writer) error {
	flags := flag.NewFlagSet("experiment delete", flag.ContinueOnError)
	flags.SetOutput(errOut)
	yes := flags.Bool("yes", false, "confirm deletion of the workflow and its S3 data")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return nil
		}
		return err
	}
	if flags.NArg() != 1 {
		return errors.New("specify exactly one workflow: experiment delete [--yes] WORKFLOW_NAME")
	}
	plan, err := prepareDeletion(ctx, c, flags.Arg(0))
	if err != nil {
		return err
	}
	if err := plan.preview(out); err != nil {
		return err
	}
	if !*yes {
		_, err := fmt.Fprintln(out, "Preview only. Add --yes before the workflow name to delete.")
		return err
	}
	if err := plan.execute(ctx, c); err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, "Deleted experiment and its S3 data.")
	return err
}

type deletionPlan struct {
	target                              argo.DeletionTarget
	namespace, bucket, prefix, indexKey string
	keys                                []string
}

func prepareDeletion(ctx context.Context, c config.Config, name string) (deletionPlan, error) {
	client, store := argo.New(c), storage.New(c)
	target, err := client.GetDeletionTarget(ctx, name)
	if err != nil {
		return deletionPlan{}, err
	}
	id := target.Annotations["simworkflow.io/execution-id"]
	prefix := target.Annotations["simworkflow.io/result-prefix"]
	if !artifacts.ValidPrefix(prefix) || prefix != "experiments/"+id {
		return deletionPlan{}, errors.New("workflow has no matching SimWorkflow execution ID and S3 result prefix")
	}
	if bucket := target.Annotations["simworkflow.io/result-bucket"]; bucket != "" && bucket != c.S3.Bucket {
		return deletionPlan{}, errors.New("configured S3 bucket does not match the workflow result bucket")
	}
	if err := client.CheckDeletionReferences(ctx, target); err != nil {
		return deletionPlan{}, err
	}
	indexKey, err := retryIndexForDeletion(ctx, store, target, prefix)
	if err != nil {
		return deletionPlan{}, err
	}
	keys, err := store.ListKeys(ctx, prefix+"/", "")
	if err != nil {
		return deletionPlan{}, fmt.Errorf("list experiment data: %w", err)
	}
	for _, key := range keys {
		if !strings.HasPrefix(key, prefix+"/") {
			return deletionPlan{}, errors.New("S3 returned an object outside the experiment prefix")
		}
	}
	slices.Sort(keys)
	return deletionPlan{target: target, namespace: c.Argo.Namespace, bucket: c.S3.Bucket, prefix: prefix, indexKey: indexKey, keys: keys}, nil
}

func (p deletionPlan) preview(out io.Writer) error {
	if _, err := fmt.Fprintf(out, "Workflow: %s/%s\nS3 data: s3://%s/%s/ (%d objects)\n",
		p.namespace, p.target.Name, p.bucket, p.prefix, len(p.keys)); err != nil {
		return err
	}
	if p.indexKey != "" {
		if _, err := fmt.Fprintf(out, "S3 retry index: s3://%s/%s\n", p.bucket, p.indexKey); err != nil {
			return err
		}
	}
	return nil
}

func (p deletionPlan) sameTargets(current deletionPlan) bool {
	return p.target.UID == current.target.UID && p.target.Revision == current.target.Revision &&
		p.prefix == current.prefix && p.indexKey == current.indexKey && slices.Equal(p.keys, current.keys)
}

func (p deletionPlan) execute(ctx context.Context, c config.Config) error {
	client, store := argo.New(c), storage.New(c)
	target := p.target
	current, err := client.GetDeletionTarget(ctx, target.Name)
	if err != nil {
		return err
	}
	if current.UID != target.UID || current.Revision != target.Revision {
		return errors.New("workflow changed while planning deletion; check its state and retry")
	}
	// Keep the live Workflow until cleanup succeeds so a partial failure can
	// be retried by name.
	keys := p.keys
	if p.indexKey != "" {
		keys = append(slices.Clone(keys), p.indexKey)
	}
	if err := store.DeleteKeys(ctx, keys); err != nil {
		return fmt.Errorf("delete experiment data (some objects may already be removed; rerun to finish): %w", err)
	}
	if err := client.DeleteArchived(ctx, target); err != nil {
		return fmt.Errorf("S3 data deleted; could not delete the Argo archive entry: %w", err)
	}
	if err := client.Delete(ctx, target); err != nil {
		return fmt.Errorf("S3 data deleted; could not delete the Argo workflow: %w", err)
	}
	return nil
}

// Removing a parent breaks retry lineage. Remove leaf retries first and
// delete their own records from the original execution's retry index.
func retryIndexForDeletion(ctx context.Context, store *storage.Store, target argo.DeletionTarget, prefix string) (string, error) {
	rootPrefix := target.Annotations["simworkflow.io/retry-root-prefix"]
	rootName := target.Annotations["simworkflow.io/retry-root-workflow"]
	parentName := target.Annotations["simworkflow.io/retry-parent-workflow"]
	if rootPrefix == "" && rootName == "" && parentName == "" {
		rootPrefix, rootName = prefix, target.Name
	} else if !artifacts.ValidPrefix(rootPrefix) || rootPrefix == prefix || !validWorkflowName(rootName) || !validWorkflowName(parentName) {
		return "", errors.New("workflow has invalid retry annotations")
	}
	indexPrefix := rootPrefix + "/retries/"
	records, err := store.ListKeys(ctx, indexPrefix, ".json")
	if err != nil {
		return "", fmt.Errorf("list retry index: %w", err)
	}
	var indexKey string
	for _, key := range records {
		if !strings.HasPrefix(key, indexPrefix) {
			return "", errors.New("S3 returned an object outside the retry index")
		}
		var record retryRecord
		if err := store.GetJSON(ctx, key, &record); err != nil {
			return "", fmt.Errorf("read retry index: %w", err)
		}
		if !validRetryOrigin(&record.Origin) || record.Origin.RootWorkflow != rootName || record.Origin.RootPrefix != rootPrefix ||
			!artifacts.ValidPrefix(record.Prefix) || !validWorkflowName(record.Workflow) ||
			key != indexPrefix+strings.TrimPrefix(record.Prefix, "experiments/")+".json" {
			return "", errors.New("invalid retry index")
		}
		if prefix == rootPrefix || record.Origin.ParentPrefix == prefix || record.Origin.ParentWorkflow == target.Name {
			return "", fmt.Errorf("workflow has a retry (%s); delete dependent retries first", screenText(record.Workflow))
		}
		if record.Prefix == prefix || record.Workflow == target.Name {
			if record.Prefix != prefix || record.Workflow != target.Name || record.Origin.ParentWorkflow != parentName {
				return "", errors.New("retry index does not match the workflow")
			}
			indexKey = key
		}
	}
	return indexKey, nil
}
