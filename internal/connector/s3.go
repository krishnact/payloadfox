package connector

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

// S3Sender stores each delivery body as one object via S3 PUT Object with
// SigV4 signing (PRD §5.14 storage). MinIO is S3-compatible, so both "s3"
// and "minio" destination types resolve here; an explicit endpoint is always
// required (no implicit public-cloud default — tenant data must never go
// somewhere the operator did not configure).
// target_config: {"endpoint":"https://s3.example.com","region":"us-east-1",
// "bucket":"pf-events","key":"events/{{event_type}}/{{event_id}}.json",
// "access_key_id":"…","secret_access_key":"…"}.
// Only the payload body is stored (application/json); headers/auth above are
// transport config. Path-style addressing is used so custom endpoints and
// MinIO work without DNS tricks.
type s3Sender struct{}

func init() {
	Register("s3", s3Sender{})
	Register("minio", s3Sender{})
}

type s3Conf struct {
	endpoint  string
	region    string
	bucket    string
	key       string
	accessKey string
	secretKey string
}

func parseS3Target(target map[string]any) (s3Conf, error) {
	var c s3Conf
	ep, _ := target["endpoint"].(string)
	if strings.TrimSpace(ep) == "" {
		return c, fmt.Errorf("s3: target.endpoint is required")
	}
	if _, err := url.ParseRequestURI(strings.TrimSuffix(ep, "/") + "/"); err != nil {
		return c, fmt.Errorf("s3: invalid target.endpoint")
	}
	bucket, _ := target["bucket"].(string)
	if strings.TrimSpace(bucket) == "" {
		return c, fmt.Errorf("s3: target.bucket is required")
	}
	key, _ := target["key"].(string)
	if strings.TrimSpace(key) == "" {
		return c, fmt.Errorf("s3: target.key is required")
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
		return c, fmt.Errorf("s3: access_key_id and secret_access_key are required")
	}
	c.endpoint = strings.TrimSuffix(ep, "/")
	c.region = strOr(target, "region", "us-east-1")
	c.bucket = bucket
	c.key = key
	c.accessKey = ak
	c.secretKey = sk
	return c, nil
}

func strOr(m map[string]any, k, def string) string {
	if s, _ := m[k].(string); strings.TrimSpace(s) != "" {
		return s
	}
	return def
}

// signV4 builds SigV4 headers for a PUT Object via the shared signer
// (aws_sigv4.go). now is injected so tests are deterministic; production
// passes time.Now().UTC().
func (c s3Conf) signV4(canonicalURI string, body []byte, now time.Time) (auth, amzDate string) {
	host := strings.TrimPrefix(strings.TrimPrefix(c.endpoint, "https://"), "http://")
	headers := map[string]string{
		"host":                 host,
		"x-amz-content-sha256": sha256Hex(body),
		"x-amz-date":           now.Format("20060102T150405Z"),
	}
	return signAWSV4("s3", c.region, c.accessKey, c.secretKey, "PUT", canonicalURI, "", headers, body, now)
}

// objectPath escapes the key segment-wise so '/' separators survive.
func (c s3Conf) objectPath() string {
	segs := strings.Split(strings.TrimPrefix(c.key, "/"), "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return "/" + c.bucket + "/" + strings.Join(segs, "/")
}

// putObject signs and PUTs body to endpoint+path.
func (c s3Conf) putObject(ctx context.Context, body []byte) (int, string, error) {
	path := c.objectPath()
	auth, amzDate := c.signV4(path, body, time.Now().UTC())
	req, err := http.NewRequestWithContext(ctx, "PUT", c.endpoint+path, bytes.NewReader(body))
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("Authorization", auth)
	req.Header.Set("X-Amz-Date", amzDate)
	req.Header.Set("X-Amz-Content-Sha256", sha256Hex(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := httpClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	return resp.StatusCode, string(raw), nil
}

// Send renders the key template and stores the body as one S3 object.
func (s3Sender) Send(ctx context.Context, cfg Config, body []byte) Result {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	conf, err := parseS3Target(cfg.Target)
	if err != nil {
		return Result{ErrMsg: err.Error()} // bad config: permanent
	}
	if err := guardTarget(conf.endpoint); err != nil {
		return Result{ErrMsg: "ssrf guard: " + err.Error()}
	}
	vars := map[string]string{
		"event_id":    cfg.EventID,
		"event_type":  cfg.EventType,
		"delivery_id": cfg.DeliveryID,
	}
	key, err := RenderSubject(conf.key, vars)
	if err != nil {
		return Result{ErrMsg: "s3: " + err.Error()} // permanent
	}
	if strings.Contains(key, "..") {
		return Result{ErrMsg: "s3: key escapes its prefix"} // permanent
	}
	conf.key = key
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	status, raw, err := conf.putObject(ctx, body)
	if err != nil {
		return Result{Retry: true, ErrMsg: "s3: network: " + err.Error()}
	}
	ok, retry := Classify(status, false, false)
	switch {
	case ok:
		return Result{OK: true, Status: status}
	default:
		r := Result{Status: status, ErrMsg: "s3 http " + itoa(status) + ": " + snippet(raw)}
		if retry {
			r.Retry = true
		}
		return r
	}
}

func snippet(s string) string {
	s = strings.TrimSpace(s)
	if len(s) > 200 {
		return s[:200] + "…"
	}
	return s
}
