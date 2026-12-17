// Package tenant carries the tenant scope (organization/environment)
// through request and job contexts. Every query and background job must
// carry this context (PRD §10.5).
package tenant

import "context"

type ctxKey string

const (
	orgKey  ctxKey = "org_id"
	envKey  ctxKey = "env_id"
	userKey ctxKey = "user_id"
)

// WithScope returns a context carrying organization and environment IDs.
func WithScope(ctx context.Context, orgID, envID string) context.Context {
	ctx = context.WithValue(ctx, orgKey, orgID)
	return context.WithValue(ctx, envKey, envID)
}

// WithUser returns a context carrying the authenticated human user's ID.
// Only present for dashboard session requests, not Bearer API-key requests.
func WithUser(ctx context.Context, userID string) context.Context {
	return context.WithValue(ctx, userKey, userID)
}

// UserID returns the authenticated user ID from context, or "" if absent.
func UserID(ctx context.Context) string {
	v, _ := ctx.Value(userKey).(string)
	return v
}

// OrganizationID returns the organization ID from context, or "" if absent.
func OrganizationID(ctx context.Context) string {
	v, _ := ctx.Value(orgKey).(string)
	return v
}

// EnvironmentID returns the environment ID from context, or "" if absent.
func EnvironmentID(ctx context.Context) string {
	v, _ := ctx.Value(envKey).(string)
	return v
}
