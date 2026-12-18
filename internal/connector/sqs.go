package connector

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// SQSSender delivers to an Amazon SQS queue through the Query API: one
// SendMessage POST per delivery, form-encoded body, SigV4-signed with the
// shared signer (aws_sigv4.go) — no AWS SDK, same house style as s3.go.
// target_config: {"queue_url":"https://sqs.us-east-1.amazonaws.com/123/ops",
// "access_key_id":"…","secret_access_key":"…", optional "region",
// "endpoint" (LocalStack etc.), "message_group_id"/"message_deduplication_id"
// templates for FIFO queues}. The delivery JSON becomes MessageBody verbatim.
type sqsSender struct{}

func init() { Register("sqs", sqsSender{}) }

// sqsRetryCodes are the SQS error codes that are transient (docs: throttling
// and internal faults); anything else in an <Error> envelope is permanent.
var sqsRetryCodes = map[string]bool{
	"Throttled":                 true,
	"ThrottlingException":       true,
	"RequestThrottled":          true,
	"RequestThrottledException": true,
	"InternalError":             true,
	"ServiceUnavailable":        true,
	"RequestExpired":            true,
	"TemporarilyUnavailable":    true,
	"QueueDeletedRecently":      true,
	"ReceiveThroughputExceeded": true,
	"SendThroughputExceeded":    true,
}

type sqsConf struct {
	queueURL  string // final POST target (endpoint override applied)
	region    string
	accessKey string
	secretKey string
	groupID   string // optional, templated (FIFO)
	dedupID   string // optional, templated (FIFO)
}

// parseSQSTarget validates the target_config and resolves region/endpoint.
func parseSQSTarget(target map[string]any) (sqsConf, error) {
	var c sqsConf
	q, _ := target["queue_url"].(string)
	if strings.TrimSpace(q) == "" {
		return c, fmt.Errorf("sqs: target.queue_url is required")
	}
	u, err := url.ParseRequestURI(q)
	if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
		return c, fmt.Errorf("sqs: invalid target.queue_url")
	}
	ak, _ := target["access_key_id"].(string)
	if ak == "" {
		ak, _ = authField(target, "access_key_id")
	}
	sk, _ := target["secret_access_key"].(string)
	if sk == "" {
		sk, _ = authField(target, "secret_access_key")
	}
	if ak == "" || sk == "" {
		return c, fmt.Errorf("sqs: access_key_id and secret_access_key are required")
	}
	// Custom endpoint (LocalStack, elasticmq, …): swap scheme+host onto the
	// queue URL so signing still derives from the configured region.
	if ep, _ := target["endpoint"].(string); strings.TrimSpace(ep) != "" {
		eu, err := url.ParseRequestURI(strings.TrimSuffix(ep, "/"))
		if err != nil || eu.Host == "" || (eu.Scheme != "https" && eu.Scheme != "http") {
			return c, fmt.Errorf("sqs: invalid target.endpoint")
		}
		u.Scheme, u.Host = eu.Scheme, eu.Host
	}
	c.queueURL = strings.TrimSuffix(u.String(), "/")
	c.region = strOr(target, "region", sqsRegionFromHost(q))
	c.accessKey = ak
	c.secretKey = sk
	return c, nil
}

// sqsRegionFromHost reads the region out of sqs.<region>.amazonaws.com;
// anything else (LocalStack, global endpoint) falls back to us-east-1.
func sqsRegionFromHost(rawURL string) string {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "us-east-1"
	}
	host := u.Hostname()
	if r, ok := strings.CutPrefix(host, "sqs."); ok {
		if r, ok := strings.CutSuffix(r, ".amazonaws.com"); ok && r != "" {
			return r
		}
	}
	return "us-east-1"
}

// sqsMessageBody renders the form payload; url.Values.Encode sorts keys so
// the signed bytes are deterministic.
func (c sqsConf) formBody(body []byte) string {
	v := url.Values{
		"Action":      {"SendMessage"},
		"Version":     {"2012-11-05"},
		"MessageBody": {string(body)},
	}
	if c.groupID != "" {
		v.Set("MessageGroupId", c.groupID)
	}
	if c.dedupID != "" {
		v.Set("MessageDeduplicationId", c.dedupID)
	}
	return v.Encode()
}

// sqsErrorCode extracts <Code>…</Code> from an SQS XML error envelope, or "".
func sqsErrorCode(raw string) string {
	i := strings.Index(raw, "<Error>")
	if i < 0 {
		return ""
	}
	j := strings.Index(raw[i:], "<Code>")
	if j < 0 {
		return "Unknown" // error envelope without a code: never treat as OK
	}
	k := strings.Index(raw[i+j:], "</Code>")
	if k < 0 {
		return "Unknown"
	}
	return strings.TrimSpace(raw[i+j+len("<Code>") : i+j+k])
}

// classifySQS maps an HTTP outcome plus the XML error envelope to shared
// semantics: 2xx without <Error> → OK; SQS transient codes plus 408/429/5xx
// → Retry; anything else → permanent.
func classifySQS(status int, raw string) (ok, retry bool) {
	if code := sqsErrorCode(raw); code != "" {
		return false, sqsRetryCodes[code]
	}
	return Classify(status, false, false)
}

// Send posts one SendMessage to the queue.
func (sqsSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	conf, err := parseSQSTarget(cfg.Target)
	if err != nil {
		return Result{ErrMsg: err.Error()} // bad config: permanent
	}
	if err := guardTarget(conf.queueURL); err != nil {
		return Result{ErrMsg: "ssrf guard: " + err.Error()}
	}
	vars := map[string]string{
		"event_id":    cfg.EventID,
		"event_type":  cfg.EventType,
		"delivery_id": cfg.DeliveryID,
	}
	// FIFO ids are optional; when present they template like other subjects.
	for _, f := range []struct {
		key string
		dst *string
	}{
		{"message_group_id", &conf.groupID},
		{"message_deduplication_id", &conf.dedupID},
	} {
		raw, _ := cfg.Target[f.key].(string)
		if strings.TrimSpace(raw) == "" {
			continue
		}
		rendered, err := RenderSubject(raw, vars)
		if err != nil {
			return Result{ErrMsg: "sqs: " + err.Error()} // permanent
		}
		*f.dst = rendered
	}
	form := conf.formBody(body)
	u, err := url.Parse(conf.queueURL)
	if err != nil {
		return Result{ErrMsg: "sqs: " + err.Error()}
	}
	now := time.Now().UTC()
	headers := map[string]string{
		"content-type": "application/x-www-form-urlencoded",
		"host":         u.Host,
		"x-amz-date":   now.Format("20060102T150405Z"),
	}
	auth, amzDate := signAWSV4("sqs", conf.region, conf.accessKey, conf.secretKey,
		"POST", u.EscapedPath(), "", headers, []byte(form), now)

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", conf.queueURL, strings.NewReader(form))
	if err != nil {
		return Result{ErrMsg: "sqs: bad request: " + err.Error()}
	}
	req.Header.Set("Content-Type", headers["content-type"])
	req.Header.Set("Authorization", auth)
	req.Header.Set("X-Amz-Date", amzDate)
	resp, err := httpClient.Do(req)
	if err != nil {
		return Result{Retry: true, ErrMsg: "sqs: network: " + err.Error()}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	ok, retry := classifySQS(resp.StatusCode, string(raw))
	switch {
	case ok:
		return Result{OK: true, Status: resp.StatusCode}
	default:
		r := Result{Status: resp.StatusCode, ErrMsg: "sqs http " + itoa(resp.StatusCode) + ": " + snippet(string(raw))}
		if retry {
			r.Retry = true
			r.RetryAfter = ParseRetryAfter(resp.Header.Get("Retry-After"))
		}
		return r
	}
}
