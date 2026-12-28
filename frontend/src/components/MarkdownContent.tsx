import { isValidElement, type ReactNode } from 'react';
import ReactMarkdown from 'react-markdown';
import remarkBreaks from 'remark-breaks';
import remarkGfm from 'remark-gfm';
import { parseResearchVizSpec } from '../lib/research-viz';
import { ResearchVizDashboard, ResearchVizSkeleton } from './ResearchVizBlock';

type Props = {
	content: string;
	markdown?: boolean;
	pending?: boolean;
};

function extractNodeText(node: ReactNode): string {
	if (typeof node === 'string' || typeof node === 'number') return String(node);
	if (Array.isArray(node)) return node.map(extractNodeText).join('');
	if (isValidElement<{ children?: ReactNode }>(node)) return extractNodeText(node.props.children);
	return '';
}

export function MessageContent({ content, markdown = false, pending = false }: Props) {
	if (!markdown) {
		return <div className="ai-message-content ai-message-content-plain">{content}</div>;
	}

	return (
		<div className="ai-message-content ai-markdown">
			<ReactMarkdown
				remarkPlugins={[remarkGfm, remarkBreaks]}
				skipHtml
				components={{
					a: ({ children, href }) => (
						<a href={href} target="_blank" rel="noreferrer">{children}</a>
					),
					pre: ({ children }) => {
						const child = Array.isArray(children) ? children[0] : children;
						if (isValidElement<{ className?: string; children?: ReactNode }>(child)) {
							const className = String(child.props.className || '');
							if (/\blanguage-(?:research-viz|easy-stock-viz)\b/i.test(className)) {
								const raw = extractNodeText(child.props.children);
								const spec = parseResearchVizSpec(raw);
								if (spec) return <ResearchVizDashboard spec={spec} />;
								if (pending) return <ResearchVizSkeleton />;
								return (
									<details className="rviz-fallback-raw">
										<summary>研报可视化数据未能自动解析，点击展开原始内容</summary>
										<pre>{children}</pre>
									</details>
								);
							}
						}
						return <pre>{children}</pre>;
					},
				}}
			>
				{content}
			</ReactMarkdown>
		</div>
	);
}
