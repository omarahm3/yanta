import { render } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import type { BlockNoteBlock } from "../../../shared/types/Document";
import { DocumentEditorForm } from "../DocumentEditorForm";

const { richEditorProps } = vi.hoisted(() => ({
	richEditorProps: [] as Array<{
		initialBlocks: BlockNoteBlock[];
		docKey: string;
		isLoading?: boolean;
	}>,
}));

vi.mock("../../../editor/RichEditor", () => ({
	RichEditor: (props: { initialBlocks: BlockNoteBlock[]; docKey: string; isLoading?: boolean }) => {
		richEditorProps.push(props);
		return <div data-testid="rich-editor" />;
	},
}));

vi.mock("../../../shared/hooks", () => ({
	useNotification: () => ({
		success: vi.fn(),
		error: vi.fn(),
		info: vi.fn(),
		warning: vi.fn(),
	}),
}));

vi.mock("../../../plugins/registry", () => ({
	disableExternalPluginsForEditorRecovery: vi.fn(),
	getActiveExternalPluginIds: () => [],
	hasActiveExternalPlugins: () => false,
}));

vi.mock("@/app", () => ({
	GranularErrorBoundary: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

const paragraph = (id: string, text: string): BlockNoteBlock => ({
	id,
	type: "paragraph",
	props: {},
	content: [{ type: "text", text, styles: {} }],
	children: [],
});

const renderForm = (blocks: BlockNoteBlock[], formGeneration: number) => (
	<DocumentEditorForm
		title="T"
		blocks={blocks}
		tags={[]}
		formGeneration={formGeneration}
		projectAlias="@work"
		isEditMode={true}
		isLoading={false}
		onTitleChange={vi.fn()}
		onBlocksChange={vi.fn()}
		onTagRemove={vi.fn()}
	/>
);

const last = () => richEditorProps[richEditorProps.length - 1];

describe("DocumentEditorForm - reload", () => {
	it("keeps the editor seed and key stable while typing", () => {
		richEditorProps.length = 0;
		const a = [paragraph("1", "a")];
		const b = [paragraph("1", "ab")];
		const { rerender } = render(renderForm(a, 1));
		const first = last();

		rerender(renderForm(b, 1));

		expect(last().initialBlocks).toBe(a);
		expect(last().docKey).toBe(first.docKey);
	});

	it("remounts with the disk blocks when the form generation changes", () => {
		richEditorProps.length = 0;
		const a = [paragraph("1", "a")];
		const c = [paragraph("1", "from disk")];
		const { rerender } = render(renderForm(a, 1));
		const first = last();

		rerender(renderForm(c, 2));

		expect(last().docKey).not.toBe(first.docKey);
		expect(last().initialBlocks).toBe(c);
	});

	it("does not remount when an empty document gets its first block", () => {
		richEditorProps.length = 0;
		const { rerender } = render(renderForm([], 1));
		const first = last();

		rerender(renderForm([paragraph("1", "x")], 1));

		expect(last().docKey).toBe(first.docKey);
	});

	it("waits for the first form initialization before mounting the editor", () => {
		richEditorProps.length = 0;
		render(renderForm([], 0));
		expect(last().isLoading).toBe(true);
	});
});
