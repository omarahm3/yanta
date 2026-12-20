declare global {
	interface Window {
		__YANTA_PROFILE__?: string;
	}
}

/**
 * Suffixes a localStorage key holding vault-scoped state with the YANTA_HOME
 * profile id (served as /profile.js), because Linux/macOS webviews share one
 * localStorage across profiles.
 */
export function vaultStorageKey(base: string): string {
	const profile = window.__YANTA_PROFILE__;
	if (!profile) {
		throw new Error(`vaultStorageKey(${base}): window.__YANTA_PROFILE__ is not set`);
	}
	return `${base}:${profile}`;
}
