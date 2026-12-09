package argo

import (
	"context"
	"errors"
	"net/http"
	"net/url"
)

type DeletionTarget struct {
	Name        string
	UID         string
	Revision    string
	Annotations map[string]string
}

// GetDeletionTarget validates ownership and completion without loading node data.
func (c *Client) GetDeletionTarget(ctx context.Context, name string) (DeletionTarget, error) {
	if len(name) > 253 || !workflowName.MatchString(name) {
		return DeletionTarget{}, errors.New("specify an exact workflow name (aliases and selectors are not supported)")
	}
	var workflow struct {
		Metadata struct {
			Name, Namespace, UID string
			ResourceVersion      string
			Annotations, Labels  map[string]string
		}
		Status struct{ Phase string }
	}
	query := url.Values{"fields": {"metadata.name,metadata.namespace,metadata.uid,metadata.resourceVersion,metadata.annotations,metadata.labels,status.phase"}}
	err := c.call(ctx, http.MethodGet, "/"+url.PathEscape(name)+"?"+query.Encode(), nil, &workflow)
	if err != nil {
		return DeletionTarget{}, err
	}
	meta := workflow.Metadata
	if meta.Name != name || meta.Namespace != c.config.Namespace || meta.Labels[managedLabel] != "simworkflow" {
		return DeletionTarget{}, errors.New("workflow is not managed by SimWorkflow in the configured namespace")
	}
	if !(Overview{Phase: workflow.Status.Phase}).Completed() {
		return DeletionTarget{}, errors.New("only completed workflows can be deleted; stop the workflow and wait for completion first")
	}
	if meta.Labels["workflows.argoproj.io/workflow-archiving-status"] == "Pending" {
		return DeletionTarget{}, errors.New("wait for Argo to finish archiving the workflow before deleting it")
	}
	if meta.Labels["workflows.argoproj.io/resubmitted-from-workflow"] != "" {
		return DeletionTarget{}, errors.New("workflow was resubmitted by Argo and may refer to another workflow's S3 data")
	}
	if meta.UID == "" || meta.ResourceVersion == "" {
		return DeletionTarget{}, errors.New("Argo returned no workflow UID or resource version")
	}
	return DeletionTarget{Name: name, UID: meta.UID, Revision: meta.ResourceVersion, Annotations: meta.Annotations}, nil
}

func (c *Client) DeleteArchived(ctx context.Context, target DeletionTarget) error {
	query := url.Values{"namespace": {c.config.Namespace}}
	err := c.request(ctx, http.MethodDelete, "/api/v1/archived-workflows/"+url.PathEscape(target.UID)+"?"+query.Encode(), nil, nil)
	if err == httpStatusError(http.StatusNotFound) {
		return nil
	}
	return err
}

// CheckDeletionReferences also checks for live retries missing their S3 index.
func (c *Client) CheckDeletionReferences(ctx context.Context, target DeletionTarget) error {
	items, err := c.list(ctx, true)
	if err != nil {
		return err
	}
	for _, item := range items {
		if item.Name == target.Name {
			continue
		}
		if item.annotations["simworkflow.io/result-prefix"] == target.Annotations["simworkflow.io/result-prefix"] {
			return errors.New("another workflow references the same S3 result prefix")
		}
		if item.annotations["simworkflow.io/retry-parent-workflow"] == target.Name ||
			item.annotations["simworkflow.io/retry-root-workflow"] == target.Name {
			return errors.New("another workflow retries this experiment; delete dependent retries first")
		}
	}
	return nil
}

func (c *Client) Delete(ctx context.Context, target DeletionTarget) error {
	// Argo's REST handler may ignore Kubernetes DeleteOptions, so check the
	// identity again before sending its name-based delete request.
	current, err := c.GetDeletionTarget(ctx, target.Name)
	if err != nil {
		return err
	}
	if current.UID != target.UID || current.Revision != target.Revision {
		return errors.New("workflow changed during deletion; check its state and retry")
	}
	return c.call(ctx, http.MethodDelete, "/"+url.PathEscape(target.Name), nil, nil)
}
