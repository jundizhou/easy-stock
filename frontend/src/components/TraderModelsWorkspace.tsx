import { Compass } from 'lucide-react';
import { useState } from 'react';
import type { BackendConfig } from '../lib/backend';
import { XueZongMarketView } from './XueZongMarketView';
import './trader-models.css';

export type TraderModelTabID = 'xuezong-market';

type TraderModelTabSpec = {
	id: TraderModelTabID;
	label: string;
	badge: string;
	description: string;
};

const TRADER_MODEL_TABS: TraderModelTabSpec[] = [
	{
		id: 'xuezong-market',
		label: '学总看市场',
		badge: '14周期六态',
		description: '反诈先锋多周期技术结构（两组并行严禁混排）+ 老韭菜市场宽度过滤层',
	},
];

export function TraderModelsWorkspace({
	config,
	refreshKey,
}: {
	config: BackendConfig | null;
	refreshKey: number;
}) {
	const [activeTab, setActiveTab] = useState<TraderModelTabID>('xuezong-market');
	const activeSpec = TRADER_MODEL_TABS.find((tab) => tab.id === activeTab) || TRADER_MODEL_TABS[0];

	return (
		<section className="trader-models-workspace" aria-label="游资模型工作台">
			<header className="tm-head">
				<div className="tm-head-left">
					<div className="tm-subtabs" role="tablist" aria-label="游资模型列表">
						{TRADER_MODEL_TABS.map((tab) => (
							<button
								type="button"
								key={tab.id}
								role="tab"
								aria-selected={activeTab === tab.id}
								className={activeTab === tab.id ? 'active' : ''}
								onClick={() => setActiveTab(tab.id)}
							>
								<Compass size={14} aria-hidden="true" />
								<span>{tab.label}</span>
								<span className="tm-subtab-badge">{tab.badge}</span>
							</button>
						))}
					</div>
				</div>
				<span className="tm-head-meta">{activeSpec.description}</span>
			</header>

			{activeTab === 'xuezong-market' && (
				<XueZongMarketView config={config} refreshKey={refreshKey} />
			)}
		</section>
	);
}
