package main

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"sync"
	"testing"

	"simworkflow/internal/config"
)

func TestExperimentDelete(t *testing.T) {
	const id = "0123456789abcdef0123456789abcdef"
	const prefix = "experiments/" + id + "/"
	for _, tc := range []struct {
		name, phase, wantError     string
		confirm, s3Failure, shared bool
		tui, changed               bool
		wantWrites                 []string
	}{
		{name: "preview", phase: "Succeeded"},
		{name: "confirm", phase: "Succeeded", confirm: true, wantWrites: []string{"s3", "archive", "workflow"}},
		{name: "partial S3 failure", phase: "Succeeded", confirm: true, s3Failure: true, wantError: "rerun to finish", wantWrites: []string{"s3"}},
		{name: "TUI confirm", phase: "Succeeded", tui: true, confirm: true, wantWrites: []string{"s3", "archive", "workflow"}},
		{name: "TUI cancel", phase: "Succeeded", tui: true},
		{name: "TUI targets changed", phase: "Succeeded", tui: true, confirm: true, changed: true, wantError: "deletion targets changed"},
		{name: "running", phase: "Running", confirm: true, wantError: "only completed"},
		{name: "shared prefix", phase: "Succeeded", confirm: true, shared: true, wantError: "same S3 result prefix"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var mu sync.Mutex
			var writes []string
			var dataLists int
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				mu.Lock()
				defer mu.Unlock()
				annotations := map[string]string{"simworkflow.io/execution-id": id, "simworkflow.io/result-prefix": strings.TrimSuffix(prefix, "/")}
				switch r.Method + " " + r.URL.Path {
				case "GET /api/v1/workflows/default/test-workflow":
					fmt.Fprintf(w, `{"metadata":{"name":"test-workflow","namespace":"default","uid":"workflow-uid","resourceVersion":"42","labels":{"app.kubernetes.io/managed-by":"simworkflow"},"annotations":{"simworkflow.io/execution-id":%q,"simworkflow.io/result-prefix":%q}},"status":{"phase":%q}}`, id, strings.TrimSuffix(prefix, "/"), tc.phase)
				case "GET /api/v1/workflows/default":
					items := []any{}
					if tc.shared {
						items = append(items, map[string]any{"metadata": map[string]any{"name": "copy", "namespace": "default", "labels": map[string]string{"app.kubernetes.io/managed-by": "simworkflow"}, "annotations": annotations}})
					}
					json.NewEncoder(w).Encode(map[string]any{"items": items})
				case "GET /results":
					if tc.phase != "Succeeded" || tc.shared || r.URL.Query().Get("list-type") != "2" {
						t.Errorf("unexpected S3 list: %s", r.URL)
					}
					w.Header().Set("Content-Type", "application/xml")
					switch r.URL.Query().Get("prefix") {
					case prefix + "retries/":
						fmt.Fprint(w, "<ListBucketResult><IsTruncated>false</IsTruncated></ListBucketResult>")
					case prefix:
						dataLists++
						if tc.changed && dataLists > 1 {
							fmt.Fprint(w, "<ListBucketResult><IsTruncated>false</IsTruncated></ListBucketResult>")
							return
						}
						fmt.Fprintf(w, "<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>%splan.json</Key></Contents></ListBucketResult>", prefix)
					default:
						t.Errorf("unexpected S3 prefix: %s", r.URL)
						w.WriteHeader(http.StatusBadRequest)
					}
				case "POST /results":
					writes = append(writes, "s3")
					var batch struct {
						Keys []string `xml:"Object>Key"`
					}
					if err := xml.NewDecoder(r.Body).Decode(&batch); err != nil || !reflect.DeepEqual(batch.Keys, []string{prefix + "plan.json"}) {
						t.Errorf("unexpected delete batch: %+v (%v)", batch, err)
					}
					w.Header().Set("Content-Type", "application/xml")
					if tc.s3Failure {
						fmt.Fprint(w, "<DeleteResult><Error><Code>AccessDenied</Code></Error></DeleteResult>")
					} else {
						fmt.Fprint(w, "<DeleteResult/>")
					}
				case "DELETE /api/v1/archived-workflows/workflow-uid":
					writes = append(writes, "archive")
					w.WriteHeader(http.StatusNotFound)
				case "DELETE /api/v1/workflows/default/test-workflow":
					writes = append(writes, "workflow")
					w.WriteHeader(http.StatusOK)
				default:
					t.Errorf("unexpected request: %s %s", r.Method, r.URL)
					w.WriteHeader(http.StatusBadRequest)
				}
			}))
			defer server.Close()
			settings := map[string]string{
				"ARGO_WORKFLOW_SERVER": server.URL, "ARGO_WORKFLOW_NAMESPACE": "default",
				"S3_ENDPOINT": server.URL, "S3_BUCKET": "results", "S3_ACCESS_KEY_ID": "test", "S3_SECRET_ACCESS_KEY": "test",
			}
			args := []string{"--config", "", "--env-file", "", "experiment", "delete"}
			if tc.confirm {
				args = append(args, "--yes")
			}
			var out, errOut bytes.Buffer
			lookup := func(k string) (string, bool) { v, ok := settings[k]; return v, ok }
			var err error
			if tc.tui {
				load := func() (config.Config, error) {
					c, err := config.LoadArgo(lookup)
					if err != nil {
						return c, err
					}
					s3, err := config.LoadS3(lookup)
					c.S3 = s3.S3
					return c, err
				}
				plan, prepareErr := experimentActions(context.Background(), load, load)("Delete", "test-workflow")
				if prepareErr != nil {
					t.Fatal(prepareErr)
				}
				for _, want := range []string{"default/test-workflow", "archive entry", "s3://results/" + prefix + " (1 objects)"} {
					if !strings.Contains(plan.details, want) {
						t.Fatal(plan.details)
					}
				}
				mu.Lock()
				before := len(writes)
				mu.Unlock()
				if before != 0 {
					t.Fatal("TUI preview performed writes")
				}
				if tc.confirm {
					err = plan.execute(nil, &out)
				}
			} else {
				err = run(append(args, "test-workflow"), lookup, &out, &errOut)
			}
			if tc.wantError == "" && err != nil || tc.wantError != "" && (err == nil || !strings.Contains(err.Error(), tc.wantError)) {
				t.Fatalf("unexpected result: %v (%s)", err, errOut.String())
			}
			mu.Lock()
			defer mu.Unlock()
			if !reflect.DeepEqual(writes, tc.wantWrites) {
				t.Fatalf("writes = %v, want %v", writes, tc.wantWrites)
			}
			if tc.name == "preview" && !strings.Contains(out.String(), "(1 objects)") {
				t.Fatalf("preview did not report the object count: %s", out.String())
			}
		})
	}
}
