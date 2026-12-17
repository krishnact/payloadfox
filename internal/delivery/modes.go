package delivery

import "fmt"

// Fan-out modes the execution engine actually runs. The routes table CHECK
// also allows 'load_balanced'; nothing consumes it yet. Chosen approach for
// unsupported modes (honest minimum, no silent drops):
//
//  1. The API rejects unimplemented modes at route create/patch with an
//     explicit error (apps/api/inventory.go consults SupportedDestMode).
//  2. ResolveMatches cannot assume old rows are valid (a route could predate
//     the validation or be written straight to SQL), so an event matching a
//     route with an unsupported mode gets permanent-failure dead_letter
//     deliveries carrying UnsupportedModeError as last_error — visible in the
//     event/delivery explorer, never silently skipped.
const (
	// ModeParallel fires all destination deliveries independently.
	ModeParallel = "parallel"
	// ModeSequential runs one destination at a time in
	// route_destinations.execution_order: ClaimDue releases a delivery only
	// after every earlier sibling of the same (event, route) succeeded, and
	// settle cancels the not-yet-run tail when one delivery dies
	// (dead_letter, incl. exhausted retries). Disabled/removed earlier
	// destinations have no delivery row, so the chain skips them.
	ModeSequential = "sequential"
)

// SupportedDestMode reports whether the delivery engine executes mode.
// 'sequential' gating lives in SQL (ClaimDue / settle), so this is the single
// list both resolve and the API boundary consult.
func SupportedDestMode(mode string) bool {
	return mode == ModeParallel || mode == ModeSequential
}

// UnsupportedModeError is the explicit explanation surfaced at the API
// boundary and recorded on dead_letter deliveries for unimplemented modes.
func UnsupportedModeError(mode string) string {
	return fmt.Sprintf("destination_mode %q is not implemented yet; use %s or %s", mode, ModeParallel, ModeSequential)
}
