// Package config loads service configuration from environment variables.
package config

import (
	"fmt"
	"os"
	"strings"

	"github.com/stacklab-cs/payloadfox/internal/secrets"
)

// Edition selects the product edition. "oss" (default) runs the gateway with
// no plan quotas — self-hosters get unlimited events. "cloud" enables
// plan-based quota enforcement and the billing subscription endpoints, the
// behaviour used by the managed payloadfox.com service.
const (
	EditionOSS   = "oss"
	EditionCloud = "cloud"
)

// Config holds runtime configuration for API, worker, and scheduler.
type Config struct {
	Port        string
	DatabaseURL string
	RedisAddr   string
	// Edition is "oss" or "cloud" (see above).
	Edition string
	// TunnelAddr is the mTLS gateway listen address (worker data plane).
	TunnelAddr string
	// TunnelPublicAddr is the host:port agents should dial, advertised in the
	// generated agent command line. Defaults to TunnelAddr.
	TunnelPublicAddr string
	// TunnelCADir persists the private CA for tunnel mTLS (shared with the API).
	TunnelCADir string
	// StripeWebhookSecret verifies /v1/billing/webhook signatures. Empty
	// disables the endpoint (503) until the operator configures it.
	StripeWebhookSecret string
	// StripeSecretKey is the Stripe secret API key (sk_...) used to create
	// Checkout Sessions. Empty disables POST /v1/billing/checkout (503).
	StripeSecretKey string
	// DokuMerchantCode + DokuSecretKey authenticate to the Doku Payment API
	// (Indonesia): merchant code is the Basic-auth user, the secret keys both
	// the API call and the webhook HMAC. Both empty disables /v1/billing/doku/*.
	DokuMerchantCode string
	DokuSecretKey    string
	// CookieSecure sets the Secure flag on the dashboard session cookie.
	// Disabled by default for local HTTP development.
	CookieSecure bool
	// MetricsToken protects GET /metrics (PF_METRICS_TOKEN, _FILE supported).
	// Empty means the endpoint answers 404: operational metrics are never
	// exposed unless the operator opts in.
	MetricsToken string
	// EncryptionKey is the 32-byte AES-256-GCM master key used to encrypt
	// reusable credentials at rest (destinations/sources/SMTP). Loaded from
	// PF_ENCRYPTION_KEY (base64/hex) or PF_ENCRYPTION_KEY_FILE (auto-created
	// with 0600 when missing, default ./var/encryption.key).
	EncryptionKey []byte
	// AllowedOrigins lists the exact dashboard origins permitted to send
	// credentialed (cookie) cross-origin requests. Never wildcarded: the
	// session cookie is a bearer credential, so reflecting an arbitrary
	// Origin here would let any site ride a signed-in user's session.
	AllowedOrigins []string
}

// getenv reads an environment variable with a default.
func getenv(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// secret reads a secret from KEY, falling back to KEY_FILE (the Swarm/K8s
// convention of mounting secrets as files instead of injecting env values).
func secret(key string) (string, error) {
	if v := os.Getenv(key); v != "" {
		return v, nil
	}
	if path := os.Getenv(key + "_FILE"); path != "" {
		b, err := os.ReadFile(path)
		if err != nil {
			return "", fmt.Errorf("%s_FILE: %w", key, err)
		}
		return strings.TrimSpace(string(b)), nil
	}
	return "", nil
}

// Load reads configuration from the environment and validates it. There are
// deliberately no default credentials: DATABASE_URL must be set (directly or
// via DATABASE_URL_FILE) or the process refuses to start.
func Load() (Config, error) {
	dbURL, err := secret("DATABASE_URL")
	if err != nil {
		return Config{}, err
	}
	if dbURL == "" {
		return Config{}, fmt.Errorf("DATABASE_URL is required (e.g. postgres://user:pass@host:5432/payloadfox?sslmode=require) — see .env.example or run `docker compose up` for a full local stack")
	}
	webhookSecret, err := secret("STRIPE_WEBHOOK_SECRET")
	if err != nil {
		return Config{}, err
	}
	stripeKey, err := secret("STRIPE_SECRET_KEY")
	if err != nil {
		return Config{}, err
	}
	dokuKey, err := secret("DOKU_SECRET_KEY")
	if err != nil {
		return Config{}, err
	}
	metricsToken, err := secret("PF_METRICS_TOKEN")
	if err != nil {
		return Config{}, err
	}
	encKey, err := loadEncryptionKey()
	if err != nil {
		return Config{}, fmt.Errorf("encryption key: %w", err)
	}
	edition := strings.ToLower(getenv("EDITION", EditionOSS))
	if edition != EditionOSS && edition != EditionCloud {
		return Config{}, fmt.Errorf("EDITION must be %q or %q, got %q", EditionOSS, EditionCloud, edition)
	}
	tunnelAddr := getenv("TUNNEL_ADDR", "127.0.0.1:8443")
	return Config{
		Port:                getenv("PORT", "8080"),
		DatabaseURL:         dbURL,
		RedisAddr:           getenv("REDIS_ADDR", "127.0.0.1:6379"),
		Edition:             edition,
		TunnelAddr:          tunnelAddr,
		TunnelPublicAddr:    getenv("TUNNEL_PUBLIC_ADDR", tunnelAddr),
		TunnelCADir:         getenv("TUNNEL_CA_DIR", "./var/tunnel-ca"),
		StripeWebhookSecret: webhookSecret,
		StripeSecretKey:     stripeKey,
		DokuMerchantCode:    getenv("DOKU_MERCHANT_CODE", ""),
		DokuSecretKey:       dokuKey,
		MetricsToken:        metricsToken,
		CookieSecure:        getenv("COOKIE_SECURE", "false") == "true",
		AllowedOrigins:      strings.Split(getenv("ALLOWED_ORIGINS", "http://localhost:3000,http://127.0.0.1:3000,http://localhost:5173,http://127.0.0.1:5173"), ","),
		EncryptionKey:       encKey,
	}, nil
}

func loadEncryptionKey() ([]byte, error) {
	if raw := strings.TrimSpace(os.Getenv("PF_ENCRYPTION_KEY")); raw != "" {
		return secrets.ParseKey(raw)
	}
	path := strings.TrimSpace(os.Getenv("PF_ENCRYPTION_KEY_FILE"))
	if path == "" {
		path = "./var/encryption.key"
	}
	return secrets.LoadOrCreateKeyFile(path)
}

// IsCloud reports whether plan/billing enforcement is active.
func (c Config) IsCloud() bool { return c.Edition == EditionCloud }

// StripeCheckoutEnabled reports whether the Stripe checkout provider is fully
// configured (cloud edition + a secret API key). The dashboard shows a Stripe
// button only when true; secrets are never exposed by these booleans.
func (c Config) StripeCheckoutEnabled() bool {
	return c.IsCloud() && c.StripeSecretKey != ""
}

// DokuCheckoutEnabled reports whether the Doku payment provider is fully
// configured (cloud edition + merchant code + secret key).
func (c Config) DokuCheckoutEnabled() bool {
	return c.IsCloud() && c.DokuMerchantCode != "" && c.DokuSecretKey != ""
}
