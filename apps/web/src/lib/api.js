// JSON API client for the PayloadFox management API. Auth is the browser's
// session cookie (credentials: 'include'); the active environment travels
// as a header so one session can operate on any environment in its org.
import { get } from 'svelte/store';
import { env } from '$env/dynamic/public';
import { activeEnvironmentId } from './session.js';

// Configurable at runtime: set PUBLIC_API_URL for the deployed API origin.
// Falls back to the local dev API (localhost, matching the dashboard host so
// the SameSite=Lax session cookie is treated as same-site).
export const API_BASE = (env.PUBLIC_API_URL || 'http://localhost:8080').replace(/\/+$/, '');

export async function api(path, { method = 'GET', body, env = true } = {}) {
	const headers = { 'Content-Type': 'application/json' };
	if (env) {
		const envId = get(activeEnvironmentId);
		if (envId) headers['X-PayloadFox-Environment'] = envId;
	}
	const r = await fetch(API_BASE + path, {
		method,
		headers,
		credentials: 'include',
		body: body === undefined ? undefined : JSON.stringify(body)
	});
	const text = await r.text();
	let data = null;
	try {
		data = text ? JSON.parse(text) : null;
	} catch {
		data = { error: text.slice(0, 200) };
	}
	if (!r.ok) {
		const err = new Error(data?.error || `http ${r.status}`);
		err.status = r.status;
		throw err;
	}
	return data;
}

export const auth = {
	signup: (body) => api('/v1/auth/signup', { method: 'POST', body, env: false }),
	login: (body) => api('/v1/auth/login', { method: 'POST', body, env: false }),
	logout: () => api('/v1/auth/logout', { method: 'POST', env: false }),
	me: () => api('/v1/auth/me', { env: false }),
	switchOrg: (organizationId) =>
		api('/v1/auth/switch-org', { method: 'POST', body: { organization_id: organizationId }, env: false }),
	acceptInvite: (body) => api('/v1/auth/accept-invite', { method: 'POST', body, env: false })
};

export const orgs = {
	listProjects: () => api('/v1/projects'),
	createProject: (name) => api('/v1/projects', { method: 'POST', body: { name } }),
	// Environment listing spans all environments in the active org, so it must
	// NOT carry the X-PayloadFox-Environment header: a stale id from
	// localStorage (deleted env, switched org) would 403 and boot would wrongly
	// treat the valid session as logged out.
	listEnvironments: () => api('/v1/environments', { env: false }),
	createEnvironment: (name, projectId) =>
		api('/v1/environments', { method: 'POST', body: { name, project_id: projectId } }),
	listMembers: () => api('/v1/members'),
	invite: (email, role) => api('/v1/invites', { method: 'POST', body: { email, role } }),
	removeMember: (userId) => api(`/v1/members/${userId}`, { method: 'DELETE' }),
	emailSettings: () => api('/v1/settings/email'),
	saveEmailSettings: (body) => api('/v1/settings/email', { method: 'PUT', body }),
	testEmailSettings: () => api('/v1/settings/email/test', { method: 'POST' })
};

export const wf = {
	list: () => api('/v1/workflows'),
	create: (name) => api('/v1/workflows', { method: 'POST', body: { name } }),
	get: (id) => api(`/v1/workflows/${id}`),
	draft: (id, definition) => api(`/v1/workflows/${id}/draft`, { method: 'POST', body: { definition } }),
	validate: (id, definition) =>
		api(`/v1/workflows/${id}/validate`, { method: 'POST', body: { definition } }),
	publish: (id, version) => api(`/v1/workflows/${id}/publish`, { method: 'POST', body: { version } }),
	rollback: (id, version) => api(`/v1/workflows/${id}/rollback`, { method: 'POST', body: { version } }),
	test: (id, payload, event_type, subject, definition) =>
		api(`/v1/workflows/${id}/test`, {
			method: 'POST',
			body: { payload, event_type, subject, definition }
		}),
	versions: (id) => api(`/v1/workflows/${id}/versions`),
	executions: (id) => api(`/v1/workflows/${id}/executions`)
};

export const inv = {
	createSource: (body) => api('/v1/sources', { method: 'POST', body }),
	listSources: () => api('/v1/sources'),
	getSource: (id) => api(`/v1/sources/${id}`),
	patchSource: (id, body) => api(`/v1/sources/${id}`, { method: 'PATCH', body }),
	deleteSource: (id) => api(`/v1/sources/${id}`, { method: 'DELETE' }),
	rotateSource: (id) => api(`/v1/sources/${id}/rotate-secret`, { method: 'POST' }),
	createDestination: (body) => api('/v1/destinations', { method: 'POST', body }),
	listDestinations: () => api('/v1/destinations'),
	getDestination: (id) => api(`/v1/destinations/${id}`),
	patchDestination: (id, body) => api(`/v1/destinations/${id}`, { method: 'PATCH', body }),
	deleteDestination: (id) => api(`/v1/destinations/${id}`, { method: 'DELETE' }),
	testDestination: (id) => api(`/v1/destinations/${id}/test`, { method: 'POST' }),
	createRoute: (body) => api('/v1/routes', { method: 'POST', body }),
	listRoutes: () => api('/v1/routes'),
	getRoute: (id) => api(`/v1/routes/${id}`),
	patchRoute: (id, body) => api(`/v1/routes/${id}`, { method: 'PATCH', body }),
	deleteRoute: (id) => api(`/v1/routes/${id}`, { method: 'DELETE' }),
	enableRoute: (id) => api(`/v1/routes/${id}/enable`, { method: 'POST' }),
	disableRoute: (id) => api(`/v1/routes/${id}/disable`, { method: 'POST' }),
	testRoute: (id, payload, event_type = '', subject = '') =>
		api(`/v1/routes/${id}/test`, { method: 'POST', body: { payload, event_type, subject } })
};

export const obs = {
	listEvents: () => api('/v1/events'),
	getEvent: (id) => api(`/v1/events/${id}`),
	eventDeliveries: (id) => api(`/v1/events/${id}/deliveries`),
	listDeliveries: () => api('/v1/deliveries'),
	deliveryAttempts: (id) => api(`/v1/deliveries/${id}/attempts`),
	replayDelivery: (id) => api(`/v1/deliveries/${id}/replay`, { method: 'POST' }),
	replayBatch: (filter) => api('/v1/deliveries/replay', { method: 'POST', body: filter })
};

export const API_KEY_SCOPES = [
	'ingest:write',
	'events:read',
	'deliveries:read',
	'deliveries:replay',
	'inventory:write',
	'workflows:write',
	'tunnels:manage',
	'billing:read'
];

export const keys = {
	list: () => api('/v1/api-keys'),
	create: (name, scopes, environmentId) =>
		api('/v1/api-keys', {
			method: 'POST',
			body: { name, scopes, environment_id: environmentId || undefined }
		}),
	rotate: (id) => api(`/v1/api-keys/${id}/rotate`, { method: 'POST' }),
	revoke: (id) => api(`/v1/api-keys/${id}`, { method: 'DELETE' })
};

export const billing = {
	plans: () => api('/v1/billing/plans'),
	subscription: () => api('/v1/billing/subscription'),
	subscribe: (planCode) =>
		api('/v1/billing/subscription', { method: 'POST', body: { plan_code: planCode } }),
	// Hosted provider checkouts: resolve to { url } and navigate the browser.
	checkoutStripe: (planCode) =>
		api('/v1/billing/checkout', { method: 'POST', body: { plan_code: planCode } }),
	checkoutDoku: (planCode) =>
		api('/v1/billing/doku/checkout', { method: 'POST', body: { plan_code: planCode } }),
	usage: () => api('/v1/usage')
};

export const tunnels = {
	registerAgent: (name, projectId) =>
		api('/v1/tunnels/agents/register', { method: 'POST', body: { name, project_id: projectId }, env: false }),
	listAgents: () => api('/v1/tunnels/agents', { env: false }),
	getAgent: (id) => api(`/v1/tunnels/agents/${id}`),
	revokeAgent: (id) => api(`/v1/tunnels/agents/${id}/revoke`, { method: 'POST' }),
	listAllServices: () => api('/v1/tunnels/services', { env: false }),
	listServices: (agentId) => api(`/v1/tunnels/agents/${agentId}/services`),
	registerService: (agentId, body) =>
		api(`/v1/tunnels/agents/${agentId}/services`, { method: 'POST', body }),
	deleteService: (agentId, serviceId) =>
		api(`/v1/tunnels/agents/${agentId}/services/${serviceId}`, { method: 'DELETE' })
};
