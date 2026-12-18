package connector

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"
)

// PubsubSender publishes to a Google Cloud Pub/Sub topic over REST:
// POST /v1/projects/{project}/topics/{topic}:publish with the delivery body
// base64'd into message.data. Auth is a service-account JWT assertion
// (RS256) exchanged for an OAuth2 access token — stdlib crypto only, no new
// deps, same hand-rolled style as the AWS SigV4 signer. When the standard
// PUBSUB_EMULATOR_HOST env var is set (operator-configured, like
// PF_ALLOW_PRIVATE) the sender talks plain HTTP to the emulator and skips
// auth entirely.
// target_config: {"project":"my-proj","topic":"events-{{event_type}}",
// "credentials_json":"{...service-account key...}"}.
type pubsubSender struct{}

func init() { Register("pubsub", pubsubSender{}) }

const (
	pubsubScope    = "https://www.googleapis.com/auth/pubsub"
	googleTokenURL = "https://oauth2.googleapis.com/token"
)

// pubsubAPI is a var (not const) so stub tests can repoint the publish base
// without touching configuration — production always uses the Google origin.
var pubsubAPI = "https://pubsub.googleapis.com"

// gcpResourceName keeps templated names inside GCP's own topic charset.
// The name is interpolated into the URL path, so "/" and ".." must never
// survive — a hostile event_type could otherwise retarget the request.
var gcpResourceName = regexp.MustCompile(`^[A-Za-z0-9_.\-~+]{3,255}$`)

// gcpProjectID matches GCP project ids (lowercase letters, digits, dashes).
var gcpProjectID = regexp.MustCompile(`^[a-z][a-z0-9-]{4,28}[a-z0-9]$`)

type pubsubConf struct {
	project    string
	topicTmpl  string
	email      string
	tokenURL   string
	privateKey *rsa.PrivateKey
	keyID      string // cache discriminator: sha256 of (email|tokenURL|keyDER)
}

func parsePubsubTarget(target map[string]any) (pubsubConf, error) {
	var c pubsubConf
	c.project, _ = target["project"].(string)
	if !gcpProjectID.MatchString(c.project) {
		return c, fmt.Errorf("pubsub: target.project must be a valid GCP project id")
	}
	c.topicTmpl, _ = target["topic"].(string)
	if c.topicTmpl == "" {
		return c, fmt.Errorf("pubsub: target.topic is required")
	}
	credsRaw, _ := target["credentials_json"].(string)
	if strings.TrimSpace(credsRaw) == "" {
		if v, ok := authField(target, "credentials_json"); ok {
			credsRaw = v
		}
	}
	if credsRaw == "" {
		return c, fmt.Errorf("pubsub: credentials_json (service-account key) is required")
	}
	var sa struct {
		ClientEmail string `json:"client_email"`
		PrivateKey  string `json:"private_key"`
		TokenURI    string `json:"token_uri"`
	}
	if err := json.Unmarshal([]byte(credsRaw), &sa); err != nil {
		return c, fmt.Errorf("pubsub: credentials_json is not valid JSON: %v", err)
	}
	if sa.ClientEmail == "" || sa.PrivateKey == "" {
		return c, fmt.Errorf("pubsub: credentials_json needs client_email and private_key")
	}
	key, err := parseRSAKey(sa.PrivateKey)
	if err != nil {
		return c, fmt.Errorf("pubsub: credentials_json private_key: %w", err)
	}
	c.email = sa.ClientEmail
	c.tokenURL = googleTokenURL
	if sa.TokenURI != "" {
		c.tokenURL = sa.TokenURI // service-account keys carry their own
	}
	c.privateKey = key
	sum := sha256.Sum256([]byte(c.email + "\x00" + c.tokenURL + "\x00" + string(key.D.Bytes())))
	c.keyID = fmt.Sprintf("%x", sum[:8])
	return c, nil
}

// parseRSAKey accepts the PKCS#8 (current SA keys) and PKCS#1 (legacy) PEM
// forms Google ships in service-account JSON.
func parseRSAKey(pemStr string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(pemStr))
	if block == nil {
		return nil, fmt.Errorf("not a PEM block")
	}
	if k8, err := x509.ParsePKCS8PrivateKey(block.Bytes); err == nil {
		if rsaKey, ok := k8.(*rsa.PrivateKey); ok {
			return rsaKey, nil
		}
		return nil, fmt.Errorf("PKCS8 key is not RSA")
	}
	if k1, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
		return k1, nil
	}
	return nil, fmt.Errorf("unsupported private key format")
}

// --- OAuth2 access-token cache -------------------------------------------

type cachedToken struct {
	mu    sync.Mutex
	value string
	until time.Time
}

var pubsubTokens sync.Map // keyID -> *cachedToken

// accessToken returns a valid OAuth2 token for the service account, minting
// one via the JWT assertion grant when missing or within 60s of expiry.
// On failure it returns a ready Result (retryable only for transient token
// endpoint faults; invalid_grant is permanent).
func (c pubsubConf) accessToken(ctx context.Context) (string, *Result) {
	any0, _ := pubsubTokens.LoadOrStore(c.keyID, &cachedToken{})
	ct := any0.(*cachedToken)
	ct.mu.Lock()
	defer ct.mu.Unlock()
	if ct.value != "" && time.Now().Before(ct.until) {
		return ct.value, nil
	}
	assertion, err := c.signedJWT(time.Now())
	if err != nil {
		return "", &Result{ErrMsg: "pubsub: jwt: " + err.Error()}
	}
	form := "grant_type=" + url.QueryEscape("urn:ietf:params:oauth:grant-type:jwt-bearer") +
		"&assertion=" + url.QueryEscape(assertion)
	req, err := http.NewRequestWithContext(ctx, "POST", c.tokenURL, strings.NewReader(form))
	if err != nil {
		return "", &Result{ErrMsg: "pubsub: token request: " + err.Error()}
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", &Result{Retry: true, ErrMsg: "pubsub: token network: " + err.Error()}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		// 400 invalid_grant (bad key/email) is permanent; 5xx/429 will retry.
		r := Result{Status: resp.StatusCode, ErrMsg: "pubsub token http " + itoa(resp.StatusCode) + ": " + snippet(string(raw))}
		if resp.StatusCode == 408 || resp.StatusCode == 429 || resp.StatusCode >= 500 {
			r.Retry = true
		}
		return "", &r
	}
	var tok struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int64  `json:"expires_in"`
	}
	if err := json.Unmarshal(raw, &tok); err != nil || tok.AccessToken == "" {
		return "", &Result{ErrMsg: "pubsub: token response: no access_token"}
	}
	if tok.ExpiresIn <= 0 {
		tok.ExpiresIn = 3600
	}
	ct.value = tok.AccessToken
	ct.until = time.Now().Add(time.Duration(tok.ExpiresIn-60) * time.Second)
	return ct.value, nil
}

// signedJWT builds the RS256 assertion for the JWT bearer grant.
func (c pubsubConf) signedJWT(now time.Time) (string, error) {
	header := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"RS256","typ":"JWT"}`))
	claims, err := json.Marshal(map[string]any{
		"iss":   c.email,
		"scope": pubsubScope,
		"aud":   c.tokenURL,
		"exp":   now.Add(10 * time.Minute).Unix(),
		"iat":   now.Unix(),
	})
	if err != nil {
		return "", err
	}
	signingInput := header + "." + base64.RawURLEncoding.EncodeToString(claims)
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

// Send publishes the delivery body as one Pub/Sub message.
func (pubsubSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	conf, err := parsePubsubTarget(cfg.Target)
	if err != nil {
		return Result{ErrMsg: err.Error()} // bad config: permanent
	}
	var payloadDoc map[string]any
	_ = json.Unmarshal(body, &payloadDoc)
	if payloadDoc == nil {
		payloadDoc = map[string]any{}
	}
	// Mainstream template semantics (as in s3/mqtt/discord): {{event_id}}
	// is the real event id; payload fields are top-level strings.
	topic, err := RenderSubject(conf.topicTmpl, SubjectVars(cfg.EventType, cfg.EventID, payloadDoc))
	if err != nil {
		return Result{ErrMsg: "pubsub topic: " + err.Error()} // permanent
	}
	if !gcpResourceName.MatchString(topic) {
		return Result{ErrMsg: "pubsub: rendered topic " + fmt.Sprintf("%q", topic) + " is not a valid topic name"}
	}

	base := pubsubAPI
	authed := true
	if emu := strings.TrimSpace(os.Getenv("PUBSUB_EMULATOR_HOST")); emu != "" {
		base = "http://" + strings.TrimPrefix(strings.TrimPrefix(emu, "http://"), "https://")
		authed = false // emulator: plain HTTP, no credentials (mirrors gcloud SDKs)
	}
	urlStr := base + "/v1/projects/" + conf.project + "/topics/" + topic + ":publish"
	// The path components are regex-constrained above; still refuse any
	// traversal that slipped through before the URL is dialed.
	if strings.Contains(urlStr, "..") {
		return Result{ErrMsg: "pubsub: topic escapes its prefix"}
	}

	msg, err := json.Marshal(map[string]any{
		"messages": []map[string]string{{"data": base64.StdEncoding.EncodeToString(body)}},
	})
	if err != nil {
		return Result{ErrMsg: "pubsub: encode: " + err.Error()}
	}

	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "POST", urlStr, bytes.NewReader(msg))
	if err != nil {
		return Result{ErrMsg: "pubsub: bad request: " + err.Error()}
	}
	req.Header.Set("Content-Type", "application/json")
	if authed {
		tok, fail := conf.accessToken(ctx)
		if fail != nil {
			return *fail
		}
		req.Header.Set("Authorization", "Bearer "+tok)
	}
	resp, err := httpClient.Do(req)
	if err != nil {
		return Result{Retry: true, ErrMsg: "pubsub: network: " + err.Error()}
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	ok, retry := Classify(resp.StatusCode, false, false)
	switch {
	case ok:
		return Result{OK: true, Status: resp.StatusCode}
	default:
		r := Result{Status: resp.StatusCode, ErrMsg: "pubsub http " + itoa(resp.StatusCode) + ": " + snippet(string(raw))}
		if retry {
			r.Retry = true
			r.RetryAfter = ParseRetryAfter(resp.Header.Get("Retry-After"))
		}
		return r
	}
}
