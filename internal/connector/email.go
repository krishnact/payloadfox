package connector

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/wneessen/go-mail"
)

// EmailSender delivers event notifications over SMTP (PRD §5.14).
// target_config: {"host":"127.0.0.1","port":1025,"username":"","password":"",
// "encryption":"none|starttls|ssl","from":"payloadfox@example.com",
// "to":"ops@example.com" (or ["a","b"]), "subject":"PF {{event_type}}"}.
// Auth is used only when a username is configured.
type emailSender struct{}

func init() { Register("email", emailSender{}) }

// buildSubject renders the subject template (same placeholders as topics).
func buildSubject(tmpl, eventType, eventID string, payload map[string]any) (string, error) {
	if tmpl == "" {
		tmpl = "PayloadFox {{event_type}} {{event_id}}"
	}
	return RenderSubject(tmpl, SubjectVars(eventType, eventID, payload))
}

// buildBody renders the plain-text notification body.
func buildBody(eventType, eventID string, payload []byte) string {
	return fmt.Sprintf("PayloadFox event %s %s\n\n%s", eventType, eventID, strings.TrimSpace(string(payload)))
}

// classifyEmail maps send errors: temporary SMTP failures retry, permanent
// ones (bad addresses, rejected content) go straight to dead-letter.
func classifyEmail(err error) (retry bool, msg string) {
	var sendErr *mail.SendError
	if errors.As(err, &sendErr) {
		if sendErr.IsTemp() {
			return true, "smtp: " + sendErr.Error()
		}
		return false, "smtp: " + sendErr.Error()
	}
	return true, "smtp: " + err.Error()
}

// stringList accepts a single address or a list of addresses.
func stringList(v any) []string {
	switch t := v.(type) {
	case string:
		if t != "" {
			return []string{t}
		}
	case []any:
		var out []string
		for _, e := range t {
			if s, ok := e.(string); ok && s != "" {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// tlsOptions maps the "encryption" setting to go-mail options:
// none (plain, default), starttls (mandatory STARTTLS), ssl (implicit TLS).
func tlsOptions(target map[string]any) []mail.Option {
	switch enc, _ := target["encryption"].(string); strings.ToLower(enc) {
	case "ssl":
		return []mail.Option{mail.WithSSL(), mail.WithTLSPolicy(mail.TLSMandatory)}
	case "starttls":
		return []mail.Option{mail.WithTLSPolicy(mail.TLSMandatory)}
	default:
		return []mail.Option{mail.WithTLSPolicy(mail.NoTLS)}
	}
}

func (emailSender) Send(ctx context.Context, cfg Config, body []byte) Result {
	host, _ := cfg.Target["host"].(string)
	if host == "" {
		return Result{ErrMsg: "email destination needs host"}
	}
	from, _ := cfg.Target["from"].(string)
	if from == "" {
		return Result{ErrMsg: "email destination needs from"}
	}
	to := stringList(cfg.Target["to"])
	if len(to) == 0 {
		return Result{ErrMsg: "email destination needs to"}
	}
	var payloadDoc map[string]any
	_ = json.Unmarshal(body, &payloadDoc)
	if payloadDoc == nil {
		payloadDoc = map[string]any{}
	}
	subjTmpl, _ := cfg.Target["subject"].(string)
	subject, err := buildSubject(subjTmpl, cfg.EventType, cfg.DeliveryID, payloadDoc)
	if err != nil {
		return Result{ErrMsg: "email: " + err.Error()}
	}
	m := mail.NewMsg()
	if err := m.From(from); err != nil {
		return Result{ErrMsg: "email: bad from: " + err.Error()}
	}
	if err := m.To(to...); err != nil {
		return Result{ErrMsg: "email: bad to: " + err.Error()}
	}
	m.Subject(subject)
	m.SetBodyString(mail.TypeTextPlain, buildBody(cfg.EventType, cfg.EventID, body))
	for k, v := range cfg.Headers {
		m.SetGenHeader(mail.HeaderXMailer, k+": "+v)
	}
	port := 25
	switch t := cfg.Target["port"].(type) {
	case float64:
		port = int(t)
	case int:
		port = t
	}
	timeout := cfg.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	opts := []mail.Option{
		mail.WithPort(port),
		mail.WithTimeout(timeout),
	}
	opts = append(opts, tlsOptions(cfg.Target)...)
	if user, _ := cfg.Target["username"].(string); user != "" {
		pass, _ := cfg.Target["password"].(string)
		opts = append(opts, mail.WithSMTPAuth(mail.SMTPAuthPlain), mail.WithUsername(user), mail.WithPassword(pass))
	}
	cl, err := mail.NewClient(host, opts...)
	if err != nil {
		return Result{Retry: true, ErrMsg: "email client: " + err.Error()}
	}
	if err := cl.DialAndSendWithContext(ctx, m); err != nil {
		retry, msg := classifyEmail(err)
		return Result{Retry: retry, ErrMsg: msg}
	}
	_ = cl.Close()
	return Result{OK: true}
}
