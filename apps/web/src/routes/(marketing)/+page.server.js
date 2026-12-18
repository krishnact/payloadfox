// The open-source edition ships the dashboard only: the marketing landing,
// pricing and hosted-billing pages are part of the SaaS build, not OSS.
// Visiting the root simply goes to the login screen (or the dashboard when a
// session already exists).
import { redirect } from '@sveltejs/kit';

export function load() {
	redirect(307, '/login');
}
