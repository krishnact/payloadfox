## What & why

<!-- One paragraph: what this PR does and which problem it solves. Closes #NNN. -->

## How tested

<!-- make build vet test / make test-web / scripts/smoke.sh / manual steps -->

## Checklist

- [ ] Tenant scoping: every new query is scoped to org/project/environment
- [ ] No weakening of SSRF guard, CORS allowlist, or secret handling
- [ ] Migration (if any) is append-only, numbered, with a working `.down.sql`
- [ ] Tests added for new logic; CI covers them
- [ ] Docs updated (README / docs/ / OpenAPI) when surface changed
- [ ] Commits signed off (`git commit -s`)
