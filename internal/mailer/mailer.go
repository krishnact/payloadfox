// Package mailer sends transactional emails (invite links, SMTP test) using
// the same go-mail options as the email destination connector.
package mailer

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/wneessen/go-mail"
)

// Config is the per-organization SMTP configuration stored in
// organizations.smtp_config. Password never leaves the API.
type Config struct {
	Host       string
	Port       int
	Encryption string // none | starttls | ssl
	From       string
	Username   string
	Password   string
}

// FromMap decodes a stored smtp_config object.
func FromMap(m map[string]any) Config {
	c := Config{Port: 587, Encryption: "starttls"}
	if v, ok := m["host"].(string); ok {
		c.Host = strings.TrimSpace(v)
	}
	if v, ok := m["from"].(string); ok {
		c.From = strings.TrimSpace(v)
	}
	if v, ok := m["username"].(string); ok {
		c.Username = strings.TrimSpace(v)
	}
	if v, ok := m["password"].(string); ok {
		c.Password = v
	}
	if v, ok := m["encryption"].(string); ok && v != "" {
		c.Encryption = strings.ToLower(strings.TrimSpace(v))
	}
	if v, ok := m["port"].(float64); ok && v > 0 {
		c.Port = int(v)
	} else if v, ok := m["port"].(int); ok && v > 0 {
		c.Port = v
	}
	return c
}

// Configured reports whether the minimum fields for sending exist.
func (c Config) Configured() bool { return c.Host != "" && c.From != "" }

// Validate checks field formats before saving.
func (c Config) Validate() error {
	if c.Host == "" {
		return errors.New("SMTP host is required")
	}
	if c.From == "" || !strings.Contains(c.From, "@") {
		return errors.New("a valid From address is required")
	}
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("port must be between 1 and 65535")
	}
	switch c.Encryption {
	case "none", "starttls", "ssl":
	default:
		return errors.New("encryption must be none, starttls, or ssl")
	}
	return nil
}

// Send delivers a plain-text email.
func Send(ctx context.Context, cfg Config, to []string, subject, body string) error {
	if !cfg.Configured() {
		return errors.New("SMTP is not configured")
	}
	if len(to) == 0 {
		return errors.New("no recipients")
	}
	m := mail.NewMsg()
	if err := m.From(cfg.From); err != nil {
		return fmt.Errorf("bad from address: %w", err)
	}
	if err := m.To(to...); err != nil {
		return fmt.Errorf("bad recipient address: %w", err)
	}
	m.Subject(subject)
	m.SetBodyString(mail.TypeTextPlain, body)
	opts := []mail.Option{
		mail.WithPort(cfg.Port),
		mail.WithTimeout(12 * time.Second),
	}
	switch cfg.Encryption {
	case "ssl":
		opts = append(opts, mail.WithSSL(), mail.WithTLSPolicy(mail.TLSMandatory))
	case "starttls":
		opts = append(opts, mail.WithTLSPolicy(mail.TLSMandatory))
	default:
		opts = append(opts, mail.WithTLSPolicy(mail.NoTLS))
	}
	if cfg.Username != "" {
		opts = append(opts, mail.WithSMTPAuth(mail.SMTPAuthPlain), mail.WithUsername(cfg.Username), mail.WithPassword(cfg.Password))
	}
	cl, err := mail.NewClient(cfg.Host, opts...)
	if err != nil {
		return fmt.Errorf("SMTP client: %w", err)
	}
	defer cl.Close()
	if err := cl.DialAndSendWithContext(ctx, m); err != nil {
		return fmt.Errorf("SMTP send: %w", err)
	}
	return nil
}
