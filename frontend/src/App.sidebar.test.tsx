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

describe('App sidebar default expanded and hover-peek behavior', () => {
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

	it('defaults to expanded at 1280px so users immediately see all workspace labels', () => {
		const { container } = render(<App />);
		const frame = container.querySelector('main.workspace-frame') as HTMLElement;
		expect(frame.classList.contains('sidebar-expanded')).toBe(true);
		expect(frame.classList.contains('sidebar-collapsed')).toBe(false);
		expect(screen.getByText('收起侧栏')).toBeTruthy();
	});

	it('collapses cleanly on click without lingering peek, then peeks on subsequent hover and closes on leave or navigation', () => {
		const { container } = render(<App />);
		const frame = container.querySelector('main.workspace-frame') as HTMLElement;
		const sidebar = container.querySelector('aside.app-sidebar') as HTMLElement;

		// Collapse while mouse is over the sidebar — must stay collapsed until mouse leaves.
		fireEvent.mouseEnter(sidebar);
		fireEvent.click(screen.getByLabelText('收起侧边栏'));
		expect(frame.classList.contains('sidebar-collapsed')).toBe(true);
		expect(frame.classList.contains('sidebar-peeked')).toBe(false);
		expect(window.localStorage.getItem('easy-stock.sidebar-expanded.v1')).toBe('0');

		// Even after hover timer elapses, peek remains suppressed until pointer leaves once.
		act(() => { vi.advanceTimersByTime(300); });
		expect(frame.classList.contains('sidebar-peeked')).toBe(false);

		// Pointer leaves and re-enters collapsed sidebar -> glides open as overlay after 110ms.
		fireEvent.mouseLeave(sidebar);
		fireEvent.mouseEnter(sidebar);
		act(() => { vi.advanceTimersByTime(120); });
		expect(frame.classList.contains('sidebar-collapsed')).toBe(true);
		expect(frame.classList.contains('sidebar-peeked')).toBe(true);
		expect(screen.getByText('固定侧栏')).toBeTruthy();

		// Clicking a nav item dismisses the overlay immediately so the new page is unobstructed.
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
	});

	it('toggles pinned sidebar via Cmd/Ctrl+B outside inputs and pins when clicking expand in peek mode', () => {
		const { container } = render(<App />);
		const frame = container.querySelector('main.workspace-frame') as HTMLElement;
		const sidebar = container.querySelector('aside.app-sidebar') as HTMLElement;

		// Ctrl+B collapses the sidebar.
		fireEvent.keyDown(window, { key: 'b', ctrlKey: true });
		expect(frame.classList.contains('sidebar-collapsed')).toBe(true);
		expect(window.localStorage.getItem('easy-stock.sidebar-expanded.v1')).toBe('0');

		// Ctrl+B inside an input is ignored.
		const input = document.createElement('input');
		document.body.appendChild(input);
		fireEvent.keyDown(input, { key: 'b', ctrlKey: true });
		expect(frame.classList.contains('sidebar-collapsed')).toBe(true);
		document.body.removeChild(input);

		// Hover peek then click "固定侧栏" pins it open again.
		fireEvent.mouseLeave(sidebar);
		fireEvent.mouseEnter(sidebar);
		act(() => { vi.advanceTimersByTime(120); });
		expect(frame.classList.contains('sidebar-peeked')).toBe(true);

		fireEvent.click(screen.getByLabelText('展开侧边栏'));
		expect(frame.classList.contains('sidebar-expanded')).toBe(true);
		expect(frame.classList.contains('sidebar-peeked')).toBe(false);
		expect(window.localStorage.getItem('easy-stock.sidebar-expanded.v1')).toBe('1');
	});
});
