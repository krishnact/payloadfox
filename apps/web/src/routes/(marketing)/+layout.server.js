// Locale comes from the server hook (cookie → Accept-Language → en); this
// just surfaces it to the marketing components, which build `t` from it.
export function load({ locals }) {
	return { locale: locals.locale || 'en' };
}
