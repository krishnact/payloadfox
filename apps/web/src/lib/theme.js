import { writable } from 'svelte/store';

export const theme = writable('light');

function current() {
	if (typeof document === 'undefined') return 'light';
	return document.documentElement.dataset.theme === 'dark' ? 'dark' : 'light';
}

export function initTheme() {
	if (typeof document === 'undefined') return;
	theme.set(current());
}

export function setTheme(next) {
	if (typeof document === 'undefined') return;
	const value = next === 'dark' ? 'dark' : 'light';
	document.documentElement.dataset.theme = value;
	try {
		localStorage.setItem('pf_theme', value);
	} catch {
		/* private mode: theme still applies for the session */
	}
	theme.set(value);
}

export function toggleTheme() {
	setTheme(current() === 'dark' ? 'light' : 'dark');
}
