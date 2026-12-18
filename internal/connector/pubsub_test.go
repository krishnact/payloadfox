package connector

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"strings"
	"sync"
	"testing"
)

var (
	pubsubTestKeyOnce sync.Once
	pubsubTestKey     *rsa.PrivateKey
	pubsubTestKeyPEM  string
)

func testRSAKey(t *testing.T) {
	t.Helper()
	pubsubTestKeyOnce.Do(func() {
		k, err := rsa.GenerateKey(rand.Reader, 2048)
		if err != nil {
			panic(err)
		}
		pubsubTestKey = k
		der, err := x509.MarshalPKCS8PrivateKey(k)
		if err != nil {
			panic(err)
		}
		pubsubTestKeyPEM = string(pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: der}))
	})
}

// testServiceAccount returns a SA key JSON whose token_uri points at tokURL.
func testServiceAccount(t *testing.T, tokURL string) string {
	testRSAKey(t)
	raw, err := json.Marshal(map[string]string{
		"client_email": "publisher@proj-a-1.iam.gserviceaccount.com",
		"private_key":  pubsubTestKeyPEM,
		"token_uri":    tokURL,
	})
	if err != nil {
		t.Fatal(err)
	}
	return string(raw)
}

func pubsubTarget(credsJSON string) map[string]any {
	return map[string]any{
		"project":          "proj-a-1",
		"topic":            "events-{{event_type}}",
		"credentials_json": credsJSON,
	}
}

// fakeGoogleToken serves the JWT-bearer exchange, cryptographically verifies
// the assertion against the test key, and counts hits.
func fakeGoogleToken(t *testing.T, hits *int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		form, err := url.ParseQuery(string(body))
		if err != nil || form.Get("grant_type") != "urn:ietf:params:oauth:grant-type:jwt-bearer" {
			t.Errorf("bad token grant: %q", body)
		}
		parts := strings.Split(form.Get("assertion"), ".")
		if len(parts) != 3 {
			t.Errorf("assertion is not a JWT: %q", form.Get("assertion"))
		} else {
			sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
			sig, err := base64.RawURLEncoding.DecodeString(parts[2])
			if err != nil {
				t.Errorf("sig not base64url: %v", err)
			} else if err := rsa.VerifyPKCS1v15(&pubsubTestKey.PublicKey, crypto.SHA256, sum[:], sig); err != nil {
				t.Errorf("JWT signature invalid: %v", err)
			}
			cb, _ := base64.RawURLEncoding.DecodeString(parts[1])
			var claims map[string]any
			_ = json.Unmarshal(cb, &claims)
			if claims["scope"] != pubsubScope || claims["iss"] != "publisher@proj-a-1.iam.gserviceaccount.com" ||
				claims["aud"] == nil || claims["exp"] == nil {
				t.Errorf("bad claims: %v", claims)
			}
		}
		*hits++
		w.Header().Set("Content-Type", "application/json")
		io.WriteString(w, `{"access_token":"ya29.test-token","expires_in":3600,"token_type":"Bearer"}`)
	}))
}

// pointAPIAt redirects the publish base at a stub for this test only.
func pointAPIAt(t *testing.T, srv *httptest.Server) {
	t.Helper()
	old := pubsubAPI
	pubsubAPI = srv.URL
	t.Cleanup(func() { pubsubAPI = old })
}

// clearPubsubTokens isolates per-test token caches (httptest can reuse ports,
// which would otherwise resurrect a previous test's token).
func clearPubsubTokens() {
	pubsubTokens.Range(func(k, _ any) bool {
		pubsubTokens.Delete(k)
		return true
	})
}

func TestPubsubTargetValidation(t *testing.T) {
	creds := testServiceAccount(t, "http://127.0.0.1:9/token")
	for name, mutate := range map[string]func(map[string]any){
		"empty project": func(m map[string]any) { m["project"] = "" },
		"bad project":   func(m map[string]any) { m["project"] = "../../evil" },
		"missing topic": func(m map[string]any) { delete(m, "topic") },
		"missing creds": func(m map[string]any) { delete(m, "credentials_json") },
		"broken creds":  func(m map[string]any) { m["credentials_json"] = "{oops" },
		"keyless creds": func(m map[string]any) { m["credentials_json"] = `{"client_email":"a@b.c"}` },
		"non-PEM key":   func(m map[string]any) { m["credentials_json"] = `{"client_email":"a@b.c","private_key":"junk"}` },
	} {
		target := pubsubTarget(creds)
		mutate(target)
		if _, err := parsePubsubTarget(target); err == nil {
			t.Errorf("%s: expected error", name)
		}
	}
	c, err := parsePubsubTarget(pubsubTarget(creds))
	if err != nil || c.project != "proj-a-1" || c.tokenURL == "" || c.privateKey == nil {
		t.Fatalf("valid target rejected: %+v %v", c, err)
	}
}

// TestPubsubSendAuthFlow drives the full authenticated path: JWT assertion →
// cached OAuth2 token → signed publish with base64 message data.
func TestPubsubSendAuthFlow(t *testing.T) {
	t.Setenv("PUBSUB_EMULATOR_HOST", "")
	clearPubsubTokens()
	tokenHits := 0
	tokenSrv := fakeGoogleToken(t, &tokenHits)
	defer tokenSrv.Close()
	var gotAuth, gotPath, gotCT, gotBody string
	pubSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw, _ := io.ReadAll(r.Body)
		gotAuth, gotPath, gotCT, gotBody = r.Header.Get("Authorization"), r.URL.Path, r.Header.Get("Content-Type"), string(raw)
		io.WriteString(w, `{"messageIds":["1"]}`)
	}))
	defer pubSrv.Close()
	pointAPIAt(t, pubSrv)

	target := pubsubTarget(testServiceAccount(t, tokenSrv.URL))
	cfg := Config{Target: target, EventType: "order.paid", DeliveryID: "dlv-1"}
	if r := (pubsubSender{}).Send(context.Background(), cfg, []byte(`{"order_id":"ps-1"}`)); !r.OK {
		t.Fatalf("expected success, got %+v", r)
	}
	if gotPath != "/v1/projects/proj-a-1/topics/events-order.paid:publish" {
		t.Errorf("bad publish path %q", gotPath)
	}
	if gotAuth != "Bearer ya29.test-token" || gotCT != "application/json" {
		t.Errorf("bad auth/content-type %q %q", gotAuth, gotCT)
	}
	var pub struct {
		Messages []struct {
			Data string `json:"data"`
		} `json:"messages"`
	}
	if err := json.Unmarshal([]byte(gotBody), &pub); err != nil || len(pub.Messages) != 1 {
		t.Fatalf("publish body %q: %v", gotBody, err)
	}
	if decoded, err := base64.StdEncoding.DecodeString(pub.Messages[0].Data); err != nil ||
		string(decoded) != `{"order_id":"ps-1"}` {
		t.Errorf("bad message data %q (%v)", pub.Messages[0].Data, err)
	}
	// Second delivery reuses the cached token.
	if r := (pubsubSender{}).Send(context.Background(), cfg, []byte(`{}`)); !r.OK {
		t.Fatalf("second send: %+v", r)
	}
	if tokenHits != 1 {
		t.Errorf("token endpoint hit %d times, want 1 (cache)", tokenHits)
	}
}

func TestPubsubAccessTokenErrors(t *testing.T) {
	clearPubsubTokens()
	ctx := context.Background()
	badSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadRequest)
		io.WriteString(w, `{"error":"invalid_grant"}`)
	}))
	defer badSrv.Close()
	badConf, err := parsePubsubTarget(pubsubTarget(testServiceAccount(t, badSrv.URL)))
	if err != nil {
		t.Fatal(err)
	}
	if _, fail := badConf.accessToken(ctx); fail == nil || fail.Retry {
		t.Errorf("invalid_grant must be permanent, got %+v", fail)
	}
	deadSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer deadSrv.Close()
	deadConf, _ := parsePubsubTarget(pubsubTarget(testServiceAccount(t, deadSrv.URL)))
	if _, fail := deadConf.accessToken(ctx); fail == nil || !fail.Retry {
		t.Errorf("503 at token endpoint must retry, got %+v", fail)
	}
}

func TestPubsubEmulatorSkipsAuth(t *testing.T) {
	clearPubsubTokens()
	tokenHits := 0
	tokenSrv := fakeGoogleToken(t, &tokenHits)
	defer tokenSrv.Close()
	var gotAuth string
	pubSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		io.WriteString(w, `{"messageIds":["7"]}`)
	}))
	defer pubSrv.Close()
	t.Setenv("PUBSUB_EMULATOR_HOST", strings.TrimPrefix(pubSrv.URL, "http://"))

	r := (pubsubSender{}).Send(context.Background(), Config{
		Target: pubsubTarget(testServiceAccount(t, tokenSrv.URL)), EventType: "order.paid", DeliveryID: "dlv-1",
	}, []byte(`{"order_id":"ps-1"}`))
	if !r.OK {
		t.Fatalf("expected success, got %+v", r)
	}
	if gotAuth != "" || tokenHits != 0 {
		t.Errorf("emulator must not authenticate: auth=%q tokenHits=%d", gotAuth, tokenHits)
	}
}

func TestPubsubTopicGuards(t *testing.T) {
	t.Setenv("PUBSUB_EMULATOR_HOST", "127.0.0.1:1")
	target := pubsubTarget(testServiceAccount(t, "http://127.0.0.1:9/token"))
	// A hostile event_type must not escape the path charset.
	if r := (pubsubSender{}).Send(context.Background(), Config{
		Target: target, EventType: "x/../../v1/projects/victim", DeliveryID: "d",
	}, []byte(`{}`)); r.OK || r.Retry || !strings.Contains(r.ErrMsg, "not a valid topic") {
		t.Errorf("path-traversal topic must fail permanently, got %+v", r)
	}
	// Unknown placeholder fails like the other subject renderers.
	inject := pubsubTarget(target["credentials_json"].(string))
	inject["topic"] = "{{nope}}"
	if r := (pubsubSender{}).Send(context.Background(), Config{Target: inject, DeliveryID: "d"}, []byte(`{}`)); r.OK || r.Retry ||
		!strings.Contains(r.ErrMsg, "unknown placeholder") {
		t.Errorf("unknown placeholder must fail permanently, got %+v", r)
	}
	// Payload fields resolve (top-level strings; see RenderSubject); the
	// only failure may then be the unreachable dial target.
	dyn := pubsubTarget(target["credentials_json"].(string))
	dyn["topic"] = "orders-{{order_id}}"
	if r := (pubsubSender{}).Send(context.Background(), Config{Target: dyn, DeliveryID: "d"},
		[]byte(`{"order_id":"o-9"}`)); !r.Retry || strings.Contains(r.ErrMsg, "placeholder") {
		t.Errorf("payload template must render, got %+v", r)
	}
}

func TestPubsubErrorClassification(t *testing.T) {
	for _, tc := range []struct {
		status    int
		wantRetry bool
	}{
		{403, false}, // permission denied: permanent
		{404, false}, // unknown topic: permanent
		{400, false}, // invalid argument: permanent
		{429, true},  // resource exhausted: retry
		{500, true},  // backend error: retry
		{503, true},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
			io.WriteString(w, `{"error":{"code":`+itoa(tc.status)+`,"status":"X","message":"boom"}}`)
		}))
		t.Setenv("PUBSUB_EMULATOR_HOST", strings.TrimPrefix(srv.URL, "http://"))
		r := (pubsubSender{}).Send(context.Background(), Config{
			Target:    pubsubTarget(testServiceAccount(t, "http://127.0.0.1:9/token")),
			EventType: "t", DeliveryID: "d",
		}, []byte(`{}`))
		srv.Close()
		if r.OK || r.Retry != tc.wantRetry {
			t.Errorf("status %d: retry=%v, want %v (%+v)", tc.status, r.Retry, tc.wantRetry, r)
		}
		if r.Status != tc.status {
			t.Errorf("status %d: reported %d", tc.status, r.Status)
		}
	}
}

// TestPubsubLiveEmulator mirrors the kafka_test.go gating: it runs only when
// the developer has the Pub/Sub emulator up on PUBSUB_EMULATOR_HOST.
func TestPubsubLiveEmulator(t *testing.T) {
	if os.Getenv("PUBSUB_EMULATOR_HOST") == "" {
		t.Skip("PUBSUB_EMULATOR_HOST unset")
	}
	r := (pubsubSender{}).Send(context.Background(), Config{
		Target:    pubsubTarget(testServiceAccount(t, "http://127.0.0.1:9/token")),
		EventType: "order.paid", DeliveryID: "dlv-live",
	}, []byte(`{"order_id":"ps-live"}`))
	if !r.OK {
		t.Fatalf("emulator publish: %+v", r)
	}
}
