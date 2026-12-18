// Tiny dictionary resolver for the marketing pages (issue #20). Plain
// objects + dotted lookup, no dependencies: t(dict, 'hero.title').
import en from './en.js';
import id from './id.js';

export const dictionaries = { en, id };

/** Locales we ship dictionaries for, in preference order. */
export const locales = ['en', 'id'];

/** Default locale when nothing indicates otherwise. */
export const defaultLocale = 'en';

/**
 * t resolves a dotted path inside a dictionary. A missing key returns a
 * visible marker ([missing:hero.title]) so gaps are obvious in dev rather
 * than silently English.
 */
export function t(dict, path) {
	let node = dict;
	for (const seg of String(path).split('.')) {
		if (node == null || typeof node !== 'object' || !(seg in node)) {
			return `[missing:${path}]`;
		}
		node = node[seg];
	}
	return typeof node === 'string' ? node : `[missing:${path}]`;
}

/** makeT binds t to a locale, falling back to English for unknown locales. */
export function makeT(locale) {
	const dict = dictionaries[locale] ?? dictionaries[defaultLocale];
	return (path) => t(dict, path);
}

/**
 * pickLocale resolves the marketing locale: explicit cookie first, then the
 * Accept-Language header (highest q that we support), then English.
 */
export function pickLocale(cookieValue, acceptLanguage) {
	if (locales.includes(cookieValue)) return cookieValue;
	const wanted = (acceptLanguage || '')
		.split(',')
		.map((part) => {
			const [tag, qParam] = part.trim().split(';q=');
			const q = qParam === undefined ? 1 : Number(qParam);
			return { lang: (tag || '').trim().toLowerCase().split('-')[0], q: Number.isFinite(q) ? q : 0 };
		})
		.sort((a, b) => b.q - a.q);
	for (const { lang, q } of wanted) {
		if (q > 0 && locales.includes(lang)) return lang;
	}
	return defaultLocale;
}
