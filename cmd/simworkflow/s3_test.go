package main

import (
	"bytes"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

func TestS3UsageListsAllPagesWithOnlyS3Settings(t *testing.T) {
	var requests atomic.Int32
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		query := r.URL.Query()
		if r.Method != http.MethodGet || r.URL.Path != "/results" ||
			query.Get("list-type") != "2" || query.Get("prefix") != "runs/" {
			t.Errorf("unexpected S3 request: %s %s", r.Method, r.URL)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "application/xml")
		switch requests.Add(1) {
		case 1:
			fmt.Fprint(w, "<ListBucketResult><IsTruncated>true</IsTruncated><NextContinuationToken>next</NextContinuationToken><Contents><Key>runs/a</Key><Size>1024</Size></Contents></ListBucketResult>")
		case 2:
			if query.Get("continuation-token") != "next" {
				t.Error("missing continuation token")
			}
			fmt.Fprint(w, "<ListBucketResult><IsTruncated>false</IsTruncated><Contents><Key>runs/b</Key><Size>512</Size></Contents><Contents><Key>runs/empty</Key><Size>0</Size></Contents></ListBucketResult>")
		default:
			t.Error("unexpected additional S3 request")
			w.WriteHeader(http.StatusBadRequest)
		}
	}))
	defer server.Close()

	settings := map[string]string{
		"S3_ENDPOINT": server.URL, "S3_BUCKET": "results",
		"S3_ACCESS_KEY_ID": "test-key", "S3_SECRET_ACCESS_KEY": "test-secret",
	}
	var out, errOut bytes.Buffer
	err := run([]string{"--config", "", "--env-file", "", "s3", "usage", "--prefix", "runs/", "--format", "json"},
		func(key string) (string, bool) { value, ok := settings[key]; return value, ok }, &out, &errOut)
	if err != nil {
		t.Fatalf("s3 usage failed: %v (%s)", err, errOut.String())
	}
	if got, want := out.String(), "{\"bucket\":\"results\",\"prefix\":\"runs/\",\"objectCount\":3,\"sizeBytes\":1536}\n"; got != want {
		t.Fatalf("output = %q, want %q", got, want)
	}
}
