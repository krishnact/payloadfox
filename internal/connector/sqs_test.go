package connector

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

// TestSignAWSV4AWSTestSuite pins the shared signer against the official AWS
// SigV4 test suite (aws-sig-v4-test-suite) vectors — ground truth from AWS,
// not from this implementation.
func TestSignAWSV4AWSTestSuite(t *testing.T) {
	now := time.Date(2015, 8, 30, 12, 36, 0, 0, time.UTC)
	creds := []string{"AKIDEXAMPLE", "wJalrXUtnFEMI/K7MDENG+bPxRfiCYEXAMPLEKEY"}
	hdrs := map[string]string{"host": "example.amazonaws.com", "x-amz-date": "20150830T123600Z"}
	const want = "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20150830/us-east-1/service/aws4_request, SignedHeaders=host;x-amz-date, Signature="

	// get-vanilla: GET / with an empty body.
	auth, amz := signAWSV4("service", "us-east-1", creds[0], creds[1], "GET", "/", "", hdrs, nil, now)
	if want+"5fa00fa31553b73ebf1942676e86291e8372ff2a2260956d9b8aae1d763fbf31" != auth || amz != "20150830T123600Z" {
		t.Errorf("get-vanilla mismatch:\n got %q\n %q", auth, amz)
	}
	// get-vanilla-query-order-key-case: query params sorted by key.
	auth, _ = signAWSV4("service", "us-east-1", creds[0], creds[1], "GET", "/", "Param1=value1&Param2=value2", hdrs, nil, now)
	if want+"b97d918cfa904a5beff61c982a1b6f458b799221646efd99d3219ec94cdf2500" != auth {
		t.Errorf("query-order mismatch:\n got %q", auth)
	}
	// post-x-www-form-urlencoded: body changes the payload hash and the
	// signature; content-type participates in the canonical headers.
	hdrsForm := map[string]string{"host": "example.amazonaws.com", "x-amz-date": "20150830T123600Z", "content-type": "application/x-www-form-urlencoded"}
	auth, _ = signAWSV4("service", "us-east-1", creds[0], creds[1], "POST", "/", "", hdrsForm, []byte("Param1=value1"), now)
	if !strings.HasPrefix(auth, "AWS4-HMAC-SHA256 Credential=AKIDEXAMPLE/20150830/us-east-1/service/aws4_request, SignedHeaders=content-type;host;x-amz-date, Signature=ff11897932ad3f4e8b18135d722051e5ac45fc38421b1da7b9d196a0fe09473a") {
		t.Errorf("post-form mismatch:\n got %q", auth)
	}
}

func sqsTarget(u string) map[string]any {
	return map[string]any{
		"queue_url":         u,
		"access_key_id":     "test",
		"secret_access_key": "test",
	}
}

func TestSQSTargetValidation(t *testing.T) {
	for name, mutate := range map[string]func(map[string]any){
		"missing queue_url": func(m map[string]any) { delete(m, "queue_url") },
		"bad queue_url":     func(m map[string]any) { m["queue_url"] = "not a url" },
		"missing secret":    func(m map[string]any) { delete(m, "secret_access_key") },
		"bad endpoint":      func(m map[string]any) { m["endpoint"] = "ftp://x" },
	} {
		if _, err := parseSQSTarget(mutateRet(sqsTarget("https://sqs.us-east-1.amazonaws.com/123456789012/q"), mutate)); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	c, err := parseSQSTarget(sqsTarget("https://sqs.us-east-1.amazonaws.com/123456789012/q"))
	if err != nil || c.region != "us-east-1" || !strings.HasSuffix(c.queueURL, "/q") {
		t.Fatalf("valid target rejected: %+v %v", c, err)
	}
}

func mutateRet(m map[string]any, f func(map[string]any)) map[string]any {
	f(m)
	return m
}

func TestSQSRegionFromHost(t *testing.T) {
	for in, want := range map[string]string{
		"https://sqs.eu-central-1.amazonaws.com/123456789012/q": "eu-central-1",
		"https://sqs.us-east-1.amazonaws.com/123456789012/q":    "us-east-1",
		"https://sqs.amazonaws.com/123456789012/q":              "us-east-1",
		"http://localhost:4566/123456789012/q":                  "us-east-1",
	} {
		if got := sqsRegionFromHost(in); got != want {
			t.Errorf("region(%q) = %q, want %q", in, got, want)
		}
	}
	// Explicit region wins.
	c, err := parseSQSTarget(mutateRet(sqsTarget("http://localstack:4566/123456789012/q"),
		func(m map[string]any) { m["region"] = "ap-southeast-1" }))
	if err != nil || c.region != "ap-southeast-1" {
		t.Errorf("explicit region ignored: %+v %v", c, err)
	}
}

func TestSQSClassification(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		ok, retry bool
	}{
		{"success", 200, `<SendMessageResponse><SendMessageResult><MessageId>m</MessageId></SendMessageResult></SendMessageResponse>`, true, false},
		{"throttled-on-200", 200, `<Error><Code>Throttled</Code></Error>`, false, true},
		{"nonexistent-queue", 400, `<Error><Code>NonExistentQueue</Code></Error>`, false, false},
		{"throttled-400", 400, `<Error><Code>ThrottlingException</Code></Error>`, false, true},
		{"server-error", 500, `<Error><Code>InternalError</Code></Error>`, false, true},
		{"bare-503", 503, "", false, true},
		{"access-denied", 403, `<Error><Code>AccessDenied</Code></Error>`, false, false},
		{"bad-request-no-envelope", 400, `nonsense`, false, false},
	} {
		ok, retry := classifySQS(tc.status, tc.body)
		if ok != tc.ok || retry != tc.retry {
			t.Errorf("%s: got ok=%v retry=%v, want ok=%v retry=%v", tc.name, ok, retry, tc.ok, tc.retry)
		}
	}
}

func TestSQSSendFailsClosed(t *testing.T) {
	if r := (sqsSender{}).Send(context.Background(), Config{}, []byte(`{}`)); r.OK || r.Retry {
		t.Errorf("missing target must fail permanently, got %+v", r)
	}
	t.Setenv("PF_ALLOW_PRIVATE", "")
	if r := (sqsSender{}).Send(context.Background(), Config{
		Target: sqsTarget("http://127.0.0.1:9/123456789012/q"),
	}, []byte(`{}`)); r.OK || r.Retry || !strings.Contains(r.ErrMsg, "ssrf") {
		t.Errorf("private target must be rejected permanently, got %+v", r)
	}
	t.Setenv("PF_ALLOW_PRIVATE", "true")
	bad := sqsTarget("http://127.0.0.1:9/123456789012/q")
	bad["message_group_id"] = "{{nope}}"
	if r := (sqsSender{}).Send(context.Background(), Config{Target: bad}, []byte(`{}`)); r.OK || r.Retry {
		t.Errorf("unknown placeholder must fail permanently, got %+v", r)
	}
}

func TestSQSSendRoundTrip(t *testing.T) {
	t.Setenv("PF_ALLOW_PRIVATE", "true")
	var gotAuth, gotCT, gotBody, gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		gotMethod, gotPath = r.Method, r.URL.Path
		gotAuth, gotCT, gotBody = r.Header.Get("Authorization"), r.Header.Get("Content-Type"), string(raw)
		w.Header().Set("Content-Type", "text/xml")
		io.WriteString(w, `<SendMessageResponse xmlns="http://sqs.amazonaws.com/doc/2012-11-05/"><SendMessageResult><MessageId>abc</MessageId></SendMessageResult></SendMessageResponse>`)
	}))
	defer srv.Close()

	target := sqsTarget("https://sqs.us-east-1.amazonaws.com/123456789012/my-queue")
	target["endpoint"] = srv.URL // LocalStack-style override keeps the queue path
	r := (sqsSender{}).Send(context.Background(), Config{
		Target:    target,
		EventID:   "evt_sqs",
		EventType: "order.paid",
	}, []byte(`{"order_id":"sqs-1"}`))
	if !r.OK {
		t.Fatalf("expected success, got %+v", r)
	}
	if gotMethod != "POST" || gotPath != "/123456789012/my-queue" {
		t.Errorf("bad request line %s %s", gotMethod, gotPath)
	}
	if gotCT != "application/x-www-form-urlencoded" {
		t.Errorf("bad content-type %q", gotCT)
	}
	form, err := url.ParseQuery(gotBody)
	if err != nil {
		t.Fatalf("body is not form-encoded: %v", err)
	}
	if form.Get("Action") != "SendMessage" || form.Get("Version") != "2012-11-05" ||
		form.Get("MessageBody") != `{"order_id":"sqs-1"}` {
		t.Errorf("bad form body %q", gotBody)
	}
	// Scope must be sqs with the region from the ORIGINAL queue URL.
	if !strings.HasPrefix(gotAuth, "AWS4-HMAC-SHA256 Credential=test/") ||
		!strings.Contains(gotAuth, "/us-east-1/sqs/aws4_request") {
		t.Errorf("bad Authorization %q", gotAuth)
	}

	// FIFO ids render per delivery.
	fifo := sqsTarget(srv.URL + "/123456789012/my-queue.fifo")
	fifo["message_group_id"] = "order-{{event_type}}"
	fifo["message_deduplication_id"] = "{{event_id}}"
	if r := (sqsSender{}).Send(context.Background(), Config{
		Target: fifo, EventID: "evt_sqs2", EventType: "order.paid",
	}, []byte(`{}`)); !r.OK {
		t.Fatalf("fifo send: %+v", r)
	}
	form, _ = url.ParseQuery(gotBody)
	if form.Get("MessageGroupId") != "order-order.paid" || form.Get("MessageDeduplicationId") != "evt_sqs2" {
		t.Errorf("bad fifo attributes %q", gotBody)
	}
}

func TestSQSSendErrorStatuses(t *testing.T) {
	t.Setenv("PF_ALLOW_PRIVATE", "true")
	serve := func(status int, body string) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(status)
			io.WriteString(w, body)
		}))
	}
	cases := []struct {
		name       string
		status     int
		body       string
		wantRetry  bool
		wantErrHas string
	}{
		{"500 retries", 500, `<Error><Code>InternalError</Code></Error>`, true, "InternalError"},
		{"400 NonExistentQueue dead-letters", 400, `<Error><Code>NonExistentQueue</Code></Error>`, false, "NonExistentQueue"},
		{"403 with token region", 403, `<Error><Code>InvalidClientTokenId</Code></Error>`, false, "403"},
	}
	for _, tc := range cases {
		srv := serve(tc.status, tc.body)
		r := (sqsSender{}).Send(context.Background(), Config{
			Target:  sqsTarget(srv.URL + "/123456789012/q"),
			EventID: "e", EventType: "t",
		}, []byte(`{}`))
		srv.Close()
		if r.OK {
			t.Errorf("%s: unexpected success", tc.name)
		}
		if r.Retry != tc.wantRetry {
			t.Errorf("%s: retry=%v, want %v (%+v)", tc.name, r.Retry, tc.wantRetry, r)
		}
		if !strings.Contains(r.ErrMsg, tc.wantErrHas) {
			t.Errorf("%s: ErrMsg %q lacks %q", tc.name, r.ErrMsg, tc.wantErrHas)
		}
		if r.Status != tc.status {
			t.Errorf("%s: status %d, want %d", tc.name, r.Status, tc.status)
		}
	}
	// Network error (server already closed) must retry.
	srv := serve(200, "")
	addr := srv.URL
	srv.Close()
	if r := (sqsSender{}).Send(context.Background(), Config{
		Target: sqsTarget(addr + "/123456789012/q"),
	}, []byte(`{}`)); !r.Retry || r.OK {
		t.Errorf("network failure must retry, got %+v", r)
	}
}
