export const OFFICIAL_WEBSITE_URL = 'https://easy-stock.org';

export function openOfficialWebsite(): Promise<void> {
	const bridge = typeof window !== 'undefined' ? window.aStock : undefined;
	if (bridge?.openOfficialWebsite) {
		return bridge.openOfficialWebsite();
	}
	if (typeof window !== 'undefined' && typeof window.open === 'function') {
		window.open(OFFICIAL_WEBSITE_URL, '_blank', 'noopener,noreferrer');
	}
	return Promise.resolve();
}
