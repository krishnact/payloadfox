package connector

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"net/url"
	"time"
)

// HTTPSender POSTs JSON bodies to HTTP/HTTPS endpoints. Semantics mirror the
// original delivery executor exactly: SSRF guard, bearer auth, no redirects,
// and HTTP status classification shared via Classify.
type httpSender struct{}

func init() { Register("http", httpSender{}) }

var httpClient = &http.Client{
	CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
		return errRedirectBlocked
	},
}

type redirectBlocked struct{}

func (redirectBlocked) Error() string { return "redirects disabled" }

var errRedirectBlocked = redirectBlocked{}

func (httpSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	urlStr, _ := cfg.Target["url"].(string)
	if urlStr == "" {
		return Result{ErrMsg: "destination has no url"}
	}
	if err := guardTarget(urlStr); err != nil {
		return Result{ErrMsg: "ssrf guard: " + err.Error()}
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, "POST", urlStr, bytes.NewReader(body))
	if err != nil {
		return Result{ErrMsg: "bad request: " + err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	for k, v := range cfg.Headers {
		req.Header.Set(k, v)
	}
	if typ, _ := cfg.Auth["type"].(string); typ == "bearer" {
		if tok, _ := cfg.Auth["token"].(string); tok != "" {
			req.Header.Set("Authorization", "Bearer "+tok)
		}
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		if ue, ok := err.(*url.Error); ok && ue.Unwrap() == errRedirectBlocked {
			return Result{RetryAfter: 0, ErrMsg: "redirect blocked by policy"}
		}
		return Result{Retry: true, ErrMsg: "network: " + err.Error()}
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	ok, retry := Classify(resp.StatusCode, false, false)
	switch {
	case ok:
		return Result{OK: true, Status: resp.StatusCode}
	default:
		r := Result{Status: resp.StatusCode, ErrMsg: "http " + itoa(resp.StatusCode)}
		if retry {
			r.Retry = true
			r.RetryAfter = ParseRetryAfter(resp.Header.Get("Retry-After"))
		}
		return r
	}
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b [8]byte
	i := len(b)
	for n > 0 {
		i--
		b[i] = byte('0' + n%10)
		n /= 10
	}
	return string(b[i:])
}
