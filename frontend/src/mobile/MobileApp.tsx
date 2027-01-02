import { useCallback, useEffect, useState } from 'react';
import { BackendConfig, InstrumentAnalysis, resolveBackendConfig } from '../lib/backend';
import { StockAIAnalysisWorkspace, StockAIWorkspaceMode } from '../components/StockAIAnalysisWorkspace';
import { PortfolioInspectionWorkspace } from '../components/PortfolioInspectionWorkspace';
import { ReviewDiary } from '../components/ReviewDiary';
import { AIChatWorkspace } from '../components/AIChatWorkspace';
import { TradingMasteryDialog } from '../components/TradingMasteryDialog';
import { TokenUsageWorkspace } from '../components/TokenUsageWorkspace';
import { SettingsDrawer } from '../components/SettingsDrawer';
import { ConfirmDialogHost } from '../components/ConfirmDialog';
import { useTheme } from '../lib/theme';

type MobileRoute = 'stock-ai' | 'portfolio' | 'reviews' | 'ai' | 'mastery' | 'token-usage' | 'settings';

type ParsedRoute = {
	route: MobileRoute;
	symbol: string;
	prompt: string;
	analysisID?: string;
	section?: 'notifications' | 'llm';
};

function parseMobileHash(): ParsedRoute {
	const raw = window.location.hash.replace(/^#/, '');
	const [pathPart, queryPart] = raw.split('?');
	const params = new URLSearchParams(queryPart || '');
	const routeMap: Record<string, MobileRoute> = {
		'stock-ai': 'stock-ai',
		'portfolio': 'portfolio',
		'portfolio-inspection': 'portfolio',
		'reviews': 'reviews',
		'ai': 'ai',
		'mastery': 'mastery',
		'token-usage': 'token-usage',
		'settings': 'settings',
	};
	return {
		route: routeMap[pathPart] || 'ai',
		symbol: params.get('symbol') || '',
		prompt: params.get('prompt') || '',
		analysisID: params.get('analysis_id') || undefined,
		section: params.get('section') === 'notifications' ? 'notifications' : undefined,
	};
}

export function MobileApp() {
	useTheme();
	const [parsed, setParsed] = useState<ParsedRoute>(() => parseMobileHash());
	const [config, setConfig] = useState<BackendConfig | null>(null);
	const [configError, setConfigError] = useState('');
	const [refreshKey, setRefreshKey] = useState(0);
	const [settingsVersion, setSettingsVersion] = useState(0);
	const [settingsOpen, setSettingsOpen] = useState(false);
	const [settingsSection, setSettingsSection] = useState<'notifications' | 'llm' | undefined>(undefined);
	const [stockMode, setStockMode] = useState<StockAIWorkspaceMode>('analysis');
	const [aiPrefill, setAIPrefill] = useState(parsed.prompt);
	const [aiAnalysisID, setAIAnalysisID] = useState<string | undefined>(parsed.analysisID);

	useEffect(() => {
		const onHashChange = () => {
			const next = parseMobileHash();
			setParsed(next);
			if (next.prompt) setAIPrefill(next.prompt);
			if (next.analysisID) setAIAnalysisID(next.analysisID);
			setRefreshKey((k) => k + 1);
		};
		window.addEventListener('hashchange', onHashChange);
		return () => window.removeEventListener('hashchange', onHashChange);
	}, []);

	useEffect(() => {
		let cancelled = false;
		resolveBackendConfig()
			.then((resolved) => {
				if (!cancelled) {
					setConfig(resolved);
					setConfigError('');
				}
			})
			.catch((err) => {
				if (!cancelled) {
					setConfigError(err instanceof Error ? err.message : '无法连接本地投研引擎');
				}
			});
		return () => {
			cancelled = true;
		};
	}, []);

	const openSettings = useCallback((section?: 'notifications' | 'llm') => {
		setSettingsSection(section);
		setSettingsOpen(true);
	}, []);

	const askAI = useCallback((prompt: string, analysisID?: string) => {
		setAIPrefill(prompt);
		setAIAnalysisID(analysisID);
		window.location.hash = '#ai';
	}, []);

	const askStockAnalysisAI = useCallback((analysis: InstrumentAnalysis) => {
		const prompt = analysis.analysis_id
			? `请基于绑定的 ${analysis.name}（${analysis.symbol}）研究报告和原始证据，挑战主判断：哪些结论证据最弱、什么新增事实会改变判断、下一步应核实什么？区分原文陈述与研究推断，沿用报告时点，不编造当前行情。`
			: `请进一步分析 ${analysis.name}（${analysis.symbol}）的核心逻辑与风险。`;
		askAI(prompt, analysis.analysis_id);
	}, [askAI]);

	if (configError) {
		return (
			<main className="mobile-hybrid-shell mobile-hybrid-error">
				<strong>本地后端连接失败</strong>
				<p>{configError}</p>
			</main>
		);
	}

	return (
		<main className="mobile-hybrid-shell">
			{parsed.route === 'stock-ai' && (
				<StockAIAnalysisWorkspace
					config={config}
					refreshKey={refreshKey}
					settingsVersion={settingsVersion}
					mode={stockMode}
					onModeChange={setStockMode}
					initialAnalysis={null}
					onInitialAnalysisConsumed={() => undefined}
					onAskAI={askStockAnalysisAI}
					onOpenSettings={() => openSettings('llm')}
				/>
			)}
			{parsed.route === 'portfolio' && (
				<PortfolioInspectionWorkspace
					config={config}
					refreshKey={refreshKey}
					onOpenNotificationSettings={() => openSettings('notifications')}
					onOpenSettings={() => openSettings('llm')}
					onOpenStockAnalysis={() => {
						window.location.hash = '#stock-ai';
					}}
				/>
			)}
			{parsed.route === 'reviews' && (
				<ReviewDiary
					config={config}
					refreshKey={refreshKey}
					onOpenNotificationSettings={() => openSettings('notifications')}
				/>
			)}
			{parsed.route === 'ai' && (
				<AIChatWorkspace
					config={config}
					refreshKey={refreshKey}
					hidden={false}
					initialPrompt={aiPrefill}
					initialAnalysisID={aiAnalysisID}
					onInitialPromptConsumed={() => {
						setAIPrefill('');
						setAIAnalysisID(undefined);
					}}
					onOpenSettings={() => openSettings('llm')}
				/>
			)}
			{parsed.route === 'token-usage' && <TokenUsageWorkspace config={config} refreshKey={refreshKey} />}
			{parsed.route === 'mastery' && (
				<TradingMasteryDialog
					config={config}
					onAskAI={(prompt) => askAI(prompt)}
					onClose={() => {
						window.history.back();
					}}
				/>
			)}

			<ConfirmDialogHost />
			<SettingsDrawer
				config={config}
				open={settingsOpen || parsed.route === 'settings'}
				initialSection={settingsSection || parsed.section}
				onClose={() => {
					setSettingsOpen(false);
					setSettingsSection(undefined);
					if (parsed.route === 'settings') {
						window.location.hash = '#ai';
					}
				}}
				onSaved={() => {
					setSettingsVersion((v) => v + 1);
					setRefreshKey((k) => k + 1);
				}}
			/>
		</main>
	);
}
