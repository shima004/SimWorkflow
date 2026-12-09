package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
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
	client, store := argo.New(c), storage.New(c)
	target, err := client.GetDeletionTarget(ctx, flags.Arg(0))
	if err != nil {
		return err
	}
	id := target.Annotations["simworkflow.io/execution-id"]
	prefix := target.Annotations["simworkflow.io/result-prefix"]
	if !artifacts.ValidPrefix(prefix) || prefix != "experiments/"+id {
		return errors.New("workflow has no matching SimWorkflow execution ID and S3 result prefix")
	}
	if bucket := target.Annotations["simworkflow.io/result-bucket"]; bucket != "" && bucket != c.S3.Bucket {
		return errors.New("configured S3 bucket does not match the workflow result bucket")
	}
	if err := client.CheckDeletionReferences(ctx, target); err != nil {
		return err
	}
	indexKey, err := retryIndexForDeletion(ctx, store, target, prefix)
	if err != nil {
		return err
	}
	keys, err := store.ListKeys(ctx, prefix+"/", "")
	if err != nil {
		return fmt.Errorf("list experiment data: %w", err)
	}
	for _, key := range keys {
		if !strings.HasPrefix(key, prefix+"/") {
			return errors.New("S3 returned an object outside the experiment prefix")
		}
	}
	if _, err := fmt.Fprintf(out, "Workflow: %s/%s\nS3 data: s3://%s/%s/ (%d objects)\n",
		c.Argo.Namespace, target.Name, c.S3.Bucket, prefix, len(keys)); err != nil {
		return err
	}
	if indexKey != "" {
		if _, err := fmt.Fprintf(out, "S3 retry index: s3://%s/%s\n", c.S3.Bucket, indexKey); err != nil {
			return err
		}
	}
	if !*yes {
		_, err := fmt.Fprintln(out, "Preview only. Add --yes before the workflow name to delete.")
		return err
	}
	current, err := client.GetDeletionTarget(ctx, target.Name)
	if err != nil {
		return err
	}
	if current.UID != target.UID || current.Revision != target.Revision {
		return errors.New("workflow changed while planning deletion; check its state and retry")
	}
	// Keep the live Workflow until cleanup succeeds so a partial failure can
	// be retried by name.
	if indexKey != "" {
		keys = append(keys, indexKey)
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
	_, err = fmt.Fprintln(out, "Deleted experiment and its S3 data.")
	return err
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
