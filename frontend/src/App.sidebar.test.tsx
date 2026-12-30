// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen } from '@testing-library/react';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { App } from './App';

vi.mock('./lib/backend', () => ({
	resolveBackendConfig: () => new Promise(() => {}),
	requestJSON: () => new Promise(() => {}),
	buildStreamUrl: () => '',
}));

vi.mock('./lib/llm-setup', () => ({
	useLLMSetupRequired: () => false,
}));

vi.mock('./lib/use-limit-up-workspace', () => ({
	useLimitUpWorkspace: () => ({
		ladder: { data: null, state: 'idle', error: '' },
		history: { data: null, state: 'idle', error: '' },
		refresh: vi.fn(),
	}),
}));

vi.mock('./lib/use-theme-overview', () => ({
	useThemeOverview: () => ({ data: [], meta: null, state: 'idle', fetching: false, error: '', refresh: vi.fn() }),
}));

vi.mock('./lib/use-theme-constituents', () => ({
	useThemeConstituents: () => ({ data: null, status: 'idle', error: '' }),
	sameTheme: () => false,
}));

vi.mock('./lib/use-theme-klines', () => ({
	useThemeKLines: () => ({ histories: {}, failed: new Set(), historyState: 'idle', ready: 0, lines: [], klineState: 'idle', retry: vi.fn() }),
}));

vi.mock('./components/CockpitWorkspace', () => ({
	CockpitWorkspace: () => <div data-testid="cockpit-stub" />,
}));
vi.mock('./components/ReviewDiary', () => ({
	ReviewDiary: () => <div data-testid="reviews-stub" />,
}));
vi.mock('./components/LimitUpWorkspace', () => ({
	LimitUpWorkspace: () => <div data-testid="limit-up-stub" />,
}));
vi.mock('./components/MonitorWorkspace', () => ({
	MonitorWorkspace: () => <div data-testid="monitor-stub" />,
}));
vi.mock('./components/MonitorAlertToast', () => ({
	MonitorAlertToast: () => null,
}));
vi.mock('./components/SettingsDrawer', () => ({
	SettingsDrawer: () => null,
}));
vi.mock('./components/SidebarUpdateNotice', () => ({
	SidebarUpdateNotice: () => null,
}));
vi.mock('./components/AIChatWorkspace', () => ({
	AIChatWorkspace: () => <div data-testid="ai-stub" />,
}));
vi.mock('./components/MarketOverviewWorkspace', () => ({
	MarketOverviewWorkspace: () => <div data-testid="market-stub" />,
}));
vi.mock('./components/TradingMasteryDialog', () => ({
	TradingMasteryDialog: () => null,
}));
vi.mock('./components/StockAIAnalysisWorkspace', () => ({
	StockAIAnalysisWorkspace: () => <div data-testid="stock-ai-stub" />,
}));
vi.mock('./components/PortfolioInspectionWorkspace', () => ({
	PortfolioInspectionWorkspace: () => <div data-testid="portfolio-stub" />,
}));
vi.mock('./components/TokenUsageWorkspace', () => ({
	TokenUsageWorkspace: () => <div data-testid="token-usage-stub" />,
}));
vi.mock('./components/ThemeIndexPanel', () => ({
	ThemeIndexPanel: () => null,
}));
vi.mock('./components/ConfirmDialog', () => ({
	ConfirmDialogHost: () => null,
}));

describe('App sidebar default expanded, auto-collapse on tab selection, and hover-peek behavior', () => {
	beforeEach(() => {
		vi.useFakeTimers();
		window.localStorage.clear();
		window.history.replaceState(null, '', '#cockpit');
		Object.defineProperty(window, 'innerWidth', { configurable: true, writable: true, value: 1280 });
	});

	afterEach(() => {
		cleanup();
		vi.useRealTimers();
		window.localStorage.clear();
	});

	it('opens expanded by default and automatically collapses as soon as the user selects a tab', () => {
		const { container } = render(<App />);
		const frame = container.querySelector('main.workspace-frame') as HTMLElement;
		const sidebar = container.querySelector('aside.app-sidebar') as HTMLElement;

		// Opens expanded at 1280px so all workspace names are immediately visible.
		expect(frame.classList.contains('sidebar-expanded')).toBe(true);
		expect(frame.classList.contains('sidebar-collapsed')).toBe(false);
		expect(screen.getByText('收起侧栏')).toBeTruthy();

		// Selecting a tab while mouse is inside the sidebar immediately collapses it without lingering peek.
		fireEvent.mouseEnter(sidebar);
		fireEvent.click(screen.getByTitle('个股分析'));
		expect(frame.classList.contains('sidebar-collapsed')).toBe(true);
		expect(frame.classList.contains('sidebar-expanded')).toBe(false);
		expect(frame.classList.contains('sidebar-peeked')).toBe(false);

		// Even while mouse remains on the rail, peek stays suppressed until mouse leaves once.
		act(() => { vi.advanceTimersByTime(300); });
		expect(frame.classList.contains('sidebar-peeked')).toBe(false);

		// Re-opening the app later still starts expanded (auto-collapse does not force collapsed on next launch).
		cleanup();
		const { container: reopened } = render(<App />);
		const reopenedFrame = reopened.querySelector('main.workspace-frame') as HTMLElement;
		expect(reopenedFrame.classList.contains('sidebar-expanded')).toBe(true);
	});

	it('peeks as a hover overlay after collapsing, auto-hides on tab selection or leave, and stays open when explicitly pinned', () => {
		const { container } = render(<App />);
		const frame = container.querySelector('main.workspace-frame') as HTMLElement;
		const sidebar = container.querySelector('aside.app-sidebar') as HTMLElement;

		// Collapse via tab selection first.
		fireEvent.mouseEnter(sidebar);
		fireEvent.click(screen.getByTitle('大V复盘日记'));
		expect(frame.classList.contains('sidebar-collapsed')).toBe(true);

		// Pointer leaves and re-enters collapsed sidebar -> glides open as overlay after 110ms.
		fireEvent.mouseLeave(sidebar);
		fireEvent.mouseEnter(sidebar);
		act(() => { vi.advanceTimersByTime(120); });
		expect(frame.classList.contains('sidebar-collapsed')).toBe(true);
		expect(frame.classList.contains('sidebar-peeked')).toBe(true);
		expect(screen.getByText('固定侧栏')).toBeTruthy();

		// Clicking another tab while peeked dismisses the overlay immediately.
		fireEvent.click(screen.getByTitle('行情总览'));
		expect(frame.classList.contains('sidebar-peeked')).toBe(false);
		expect(frame.classList.contains('sidebar-collapsed')).toBe(true);

		// Re-hover then leave -> closes after 160ms debounce.
		fireEvent.mouseLeave(sidebar);
		fireEvent.mouseEnter(sidebar);
		act(() => { vi.advanceTimersByTime(120); });
		expect(frame.classList.contains('sidebar-peeked')).toBe(true);

		fireEvent.mouseLeave(sidebar);
		act(() => { vi.advanceTimersByTime(180); });
		expect(frame.classList.contains('sidebar-peeked')).toBe(false);

		// Explicitly pinning via "固定侧栏" keeps the sidebar expanded across tab switches.
		fireEvent.mouseEnter(sidebar);
		act(() => { vi.advanceTimersByTime(120); });
		fireEvent.click(screen.getByLabelText('展开侧边栏'));
		expect(frame.classList.contains('sidebar-expanded')).toBe(true);
		expect(window.localStorage.getItem('easy-stock.sidebar-mode.v2')).toBe('pinned');

		fireEvent.click(screen.getByTitle('监控中心'));
		expect(frame.classList.contains('sidebar-expanded')).toBe(true);
		expect(frame.classList.contains('sidebar-collapsed')).toBe(false);
	});

	it('toggles sidebar via Cmd/Ctrl+B outside inputs and unpins on collapse', () => {
		const { container } = render(<App />);
		const frame = container.querySelector('main.workspace-frame') as HTMLElement;

		// Ctrl+B collapses the sidebar and sets mode to auto.
		fireEvent.keyDown(window, { key: 'b', ctrlKey: true });
		expect(frame.classList.contains('sidebar-collapsed')).toBe(true);
		expect(window.localStorage.getItem('easy-stock.sidebar-mode.v2')).toBe('auto');

		// Ctrl+B inside an input is ignored.
		const input = document.createElement('input');
		document.body.appendChild(input);
		fireEvent.keyDown(input, { key: 'b', ctrlKey: true });
		expect(frame.classList.contains('sidebar-collapsed')).toBe(true);
		document.body.removeChild(input);

		// Ctrl+B again pins it open.
		fireEvent.keyDown(window, { key: 'b', ctrlKey: true });
		expect(frame.classList.contains('sidebar-expanded')).toBe(true);
		expect(window.localStorage.getItem('easy-stock.sidebar-mode.v2')).toBe('pinned');
	});

	it('opens the official website from the sidebar and dismisses hover-peek overlay', () => {
		const originalBridge = window.aStock;
		const openWebsiteSpy = vi.fn().mockResolvedValue(undefined);
		window.aStock = {
			getBackendConfig: vi.fn(),
			openOfficialWebsite: openWebsiteSpy,
		};
		try {
			const { container } = render(<App />);
			const frame = container.querySelector('main.workspace-frame') as HTMLElement;
			const sidebar = container.querySelector('aside.app-sidebar') as HTMLElement;

			// Expanded sidebar exposes the official website entry.
			fireEvent.click(screen.getByLabelText('访问官网'));
			expect(openWebsiteSpy).toHaveBeenCalledTimes(1);

			// Collapse, hover-peek, then click official website -> dismisses peek overlay.
			fireEvent.click(screen.getByTitle('个股分析'));
			fireEvent.mouseLeave(sidebar);
			fireEvent.mouseEnter(sidebar);
			act(() => { vi.advanceTimersByTime(120); });
			expect(frame.classList.contains('sidebar-peeked')).toBe(true);

			fireEvent.click(screen.getByLabelText('访问官网'));
			expect(openWebsiteSpy).toHaveBeenCalledTimes(2);
			expect(frame.classList.contains('sidebar-peeked')).toBe(false);
		} finally {
			window.aStock = originalBridge;
		}
	});
});
