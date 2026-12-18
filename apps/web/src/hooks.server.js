// Server hooks: the marketing locale is resolved once per request here and
// shared two ways — event.locals.locale for loads, and a %locale% token
// substitution in app.html (SvelteKit's SSR-correct pattern for <html lang>:
// the attribute is right on first paint, without client JS).
import { pickLocale } from '$lib/i18n/index.js';

/** @type {import('@sveltejs/kit').Handle} */
export async function handle({ event, resolve }) {
	event.locals.locale = pickLocale(
		event.cookies.get('pf_locale'),
		event.request.headers.get('accept-language')
	);
	const response = await resolve(event, {
		transformPageChunk: ({ html }) => html.replaceAll('%locale%', event.locals.locale)
	});
	return response;
}
