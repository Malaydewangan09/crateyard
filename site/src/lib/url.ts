const base = import.meta.env.BASE_URL.replace(/\/$/, '');

/** Prefixes a site path, such as `/docs/`, with the base the site is served under. */
export const url = (path: string): string => `${base}${path}`;

export const REPO = 'https://github.com/Malaydewangan09/crateyard';
