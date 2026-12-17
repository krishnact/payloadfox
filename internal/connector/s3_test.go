package connector

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func s3Target(url string) map[string]any {
	return map[string]any{
		"endpoint":          url,
		"region":            "us-east-1",
		"bucket":            "pf-events",
		"key":               "events/{{event_type}}/{{event_id}}.json",
		"access_key_id":     "test",
		"secret_access_key": "test",
	}
}

func TestS3TargetValidation(t *testing.T) {
	base := s3Target("http://127.0.0.1:5000")
	for name, mutate := range map[string]func(map[string]any){
		"missing endpoint": func(m map[string]any) { delete(m, "endpoint") },
		"missing bucket":   func(m map[string]any) { delete(m, "bucket") },
		"missing key":      func(m map[string]any) { delete(m, "key") },
		"missing secret":   func(m map[string]any) { delete(m, "secret_access_key") },
	} {
		m := s3Target("http://127.0.0.1:5000")
		mutate(m)
		if _, err := parseS3Target(m); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	c, err := parseS3Target(base)
	if err != nil || c.region != "us-east-1" || c.bucket != "pf-events" {
		t.Fatalf("valid target rejected: %+v %v", c, err)
	}
}

func TestS3SignV4Format(t *testing.T) {
	c, _ := parseS3Target(s3Target("http://127.0.0.1:5000"))
	now := time.Date(2026, 11, 11, 0, 0, 0, 0, time.UTC)
	auth, amzDate := c.signV4("/pf-events/events/a.json", []byte(`{}`), now)
	if amzDate != "20261111T000000Z" {
		t.Errorf("bad x-amz-date %q", amzDate)
	}
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=test/20261111/us-east-1/s3/aws4_request, SignedHeaders=host;x-amz-content-sha256;x-amz-date, Signature=") {
		t.Errorf("bad Authorization %q", auth)
	}
	sig := auth[strings.LastIndex(auth, "=")+1:]
	if len(sig) != 64 {
		t.Errorf("signature not 64 hex chars: %q", sig)
	}
	// Deterministic: same inputs sign identically.
	auth2, _ := c.signV4("/pf-events/events/a.json", []byte(`{}`), now)
	if auth != auth2 {
		t.Error("signing not deterministic")
	}
}

func TestS3SendFailsClosed(t *testing.T) {
	if r := (s3Sender{}).Send(context.Background(), Config{}, []byte(`{}`)); r.OK || r.Retry {
		t.Errorf("missing target must fail permanently, got %+v", r)
	}
	t.Setenv("PF_ALLOW_PRIVATE", "true")
	bad := s3Target("http://127.0.0.1:5000")
	bad["key"] = "{{nope}}.json"
	if r := (s3Sender{}).Send(context.Background(), Config{Target: bad},
		[]byte(`{}`)); r.OK || r.Retry {
		t.Errorf("unknown placeholder must fail permanently, got %+v", r)
	}
	t.Setenv("PF_ALLOW_PRIVATE", "")
	if r := (s3Sender{}).Send(context.Background(), Config{
		Target: s3Target("http://127.0.0.1:9"),
	}, []byte(`{}`)); r.OK || r.Retry || !strings.Contains(r.ErrMsg, "ssrf") {
		t.Errorf("private target must be rejected permanently, got %+v", r)
	}
}

func TestS3SendClassification(t *testing.T) {
	t.Setenv("PF_ALLOW_PRIVATE", "true")
	var gotPath, gotAuth, gotBody string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		gotPath, gotAuth, gotBody = r.URL.Path, r.Header.Get("Authorization"), string(raw)
		if r.Header.Get("X-Amz-Date") == "" || r.Header.Get("X-Amz-Content-Sha256") == "" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	r := (s3Sender{}).Send(context.Background(), Config{
		Target:    s3Target(srv.URL),
		EventID:   "evt_s3",
		EventType: "order.paid",
	}, []byte(`{"order_id":"s3-1"}`))
	if !r.OK {
		t.Fatalf("expected success, got %+v", r)
	}
	if gotPath != "/pf-events/events/order.paid/evt_s3.json" {
		t.Errorf("bad object path %q", gotPath)
	}
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 ") || gotBody != `{"order_id":"s3-1"}` {
		t.Errorf("bad auth/body %q %q", gotAuth, gotBody)
	}

	srv500 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer srv500.Close()
	if r := (s3Sender{}).Send(context.Background(), Config{Target: s3Target(srv500.URL)},
		[]byte(`{}`)); r.OK || !r.Retry {
		t.Errorf("5xx must be retryable, got %+v", r)
	}
	srv403 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusForbidden)
	}))
	defer srv403.Close()
	if r := (s3Sender{}).Send(context.Background(), Config{Target: s3Target(srv403.URL)},
		[]byte(`{}`)); r.OK || r.Retry {
		t.Errorf("4xx must fail permanently, got %+v", r)
	}
}

// TestS3LiveRoundTrip PUTs an object to a real S3-compatible server (moto)
// and reads it back with boto3 — an independent implementation that strictly
// validates our SigV4 signature. Gated on S3_TEST_ENDPOINT.
func TestS3LiveRoundTrip(t *testing.T) {
	endpoint := os.Getenv("S3_TEST_ENDPOINT")
	if endpoint == "" {
		t.Skip("S3_TEST_ENDPOINT unset")
	}
	boto, err := exec.LookPath("python3")
	if err != nil {
		t.Skip("python3 not available")
	}
	bucket := "pf-live-" + strings.ToLower(t.Name())
	mkbucket := "import boto3; boto3.client('s3', endpoint_url=%q, region_name='us-east-1', " +
		"aws_access_key_id='test', aws_secret_access_key='test').create_bucket(Bucket=%q)"
	if out, err := exec.Command(boto, "-c", fmt.Sprintf(mkbucket, endpoint, bucket)).CombinedOutput(); err != nil {
		t.Skipf("boto3 unavailable: %s %v", out, err)
	}
	t.Setenv("PF_ALLOW_PRIVATE", "true")
	target := s3Target(endpoint)
	target["bucket"] = bucket
	r := (s3Sender{}).Send(context.Background(), Config{
		Target:    target,
		Timeout:   15 * time.Second,
		EventID:   "evt_s3live",
		EventType: "order.paid",
	}, []byte(`{"order_id":"s3-live-1"}`))
	if !r.OK {
		t.Fatalf("send: %+v", r)
	}
	get := "import boto3,sys; print(boto3.client('s3', endpoint_url=%q, region_name='us-east-1', " +
		"aws_access_key_id='test', aws_secret_access_key='test')" +
		".get_object(Bucket=%q, Key='events/order.paid/evt_s3live.json')['Body'].read().decode())"
	out, err := exec.Command(boto, "-c", fmt.Sprintf(get, endpoint, bucket)).CombinedOutput()
	if err != nil {
		t.Fatalf("boto3 get: %s %v", out, err)
	}
	if strings.TrimSpace(string(out)) != `{"order_id":"s3-live-1"}` {
		t.Fatalf("wrong object content %q", out)
	}
	// Idempotent redelivery: same key overwritten with identical bytes.
	r = (s3Sender{}).Send(context.Background(), Config{
		Target:    target,
		Timeout:   15 * time.Second,
		EventID:   "evt_s3live",
		EventType: "order.paid",
	}, []byte(`{"order_id":"s3-live-1"}`))
	if !r.OK {
		t.Fatalf("redelivery: %+v", r)
	}
}
