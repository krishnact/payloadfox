// Dashboard session state: who's signed in, which org, which environment.
// The server session (cookie) is the source of truth for identity; these
// stores just cache what GET /v1/auth/me returned plus the user's
// environment choice (cosmetic, kept in localStorage per browser).
import { writable, get } from 'svelte/store';

export const user = writable(null); // { id, email, name } | null
export const organizations = writable([]); // [{ ID, Name, Slug, Role }]
export const activeOrgId = writable('');
export const environments = writable([]); // [{ ID, Name, Slug, ProjectID, ProjectName }]
export const activeEnvironmentId = writable('');

const ENV_STORAGE_KEY = 'pf_active_environment';

export function restoreActiveEnvironment() {
	if (typeof localStorage === 'undefined') return;
	const saved = localStorage.getItem(ENV_STORAGE_KEY);
	if (saved) activeEnvironmentId.set(saved);
}

export function setActiveEnvironment(id) {
	activeEnvironmentId.set(id);
	if (typeof localStorage !== 'undefined') localStorage.setItem(ENV_STORAGE_KEY, id);
}

export function pickDefaultEnvironment(list) {
	if (!list.length) return;
	const current = get(activeEnvironmentId);
	if (current && list.some((e) => e.ID === current)) return;
	setActiveEnvironment(list[0].ID);
}

export function clearSession() {
	user.set(null);
	organizations.set([]);
	activeOrgId.set('');
	environments.set([]);
	activeEnvironmentId.set('');
}
