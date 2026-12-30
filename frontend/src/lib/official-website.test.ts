// @vitest-environment jsdom
import { afterEach, describe, expect, it, vi } from 'vitest';
import { OFFICIAL_WEBSITE_URL, openOfficialWebsite } from './official-website';

describe('openOfficialWebsite', () => {
	const originalBridge = window.aStock;

	afterEach(() => {
		window.aStock = originalBridge;
		vi.restoreAllMocks();
	});

	it('uses Electron desktop bridge when openOfficialWebsite is available', async () => {
		const openOfficialWebsiteSpy = vi.fn().mockResolvedValue(undefined);
		const windowOpenSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
		window.aStock = {
			getBackendConfig: vi.fn(),
			openOfficialWebsite: openOfficialWebsiteSpy,
		};

		await openOfficialWebsite();

		expect(openOfficialWebsiteSpy).toHaveBeenCalledTimes(1);
		expect(windowOpenSpy).not.toHaveBeenCalled();
	});

	it('falls back to window.open with safe target features outside Electron', async () => {
		const windowOpenSpy = vi.spyOn(window, 'open').mockImplementation(() => null);
		window.aStock = undefined;

		await openOfficialWebsite();

		expect(OFFICIAL_WEBSITE_URL).toBe('https://easy-stock.org');
		expect(windowOpenSpy).toHaveBeenCalledWith('https://easy-stock.org', '_blank', 'noopener,noreferrer');
	});
});
