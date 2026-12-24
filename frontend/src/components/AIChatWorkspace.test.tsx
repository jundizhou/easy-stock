// @vitest-environment jsdom
import { cleanup, render } from '@testing-library/react';
import { afterEach, describe, expect, it } from 'vitest';
import { AIChatWorkspace } from './AIChatWorkspace';

describe('AIChatWorkspace tab persistence', () => {
	afterEach(() => {
		cleanup();
	});

	it('hides visually without unmounting when hidden prop toggles', () => {
		const { container, rerender } = render(
			<AIChatWorkspace config={null} refreshKey={0} hidden={false} onOpenSettings={() => {}} />,
		);
		const section = container.querySelector('section.ai-chat-workspace') as HTMLElement | null;
		expect(section).not.toBeNull();
		expect(section?.hidden).toBe(false);
		expect(section?.style.display).toBe('');

		rerender(
			<AIChatWorkspace config={null} refreshKey={0} hidden={true} onOpenSettings={() => {}} />,
		);
		const sameSection = container.querySelector('section.ai-chat-workspace') as HTMLElement | null;
		expect(sameSection).toBe(section);
		expect(sameSection?.hidden).toBe(true);
		expect(sameSection?.style.display).toBe('none');
	});
});
