import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import type { IndexDoc } from "../../../../bindings/yanta/internal/search/models";
import { createMiniSearch } from "../../../search-index/searchIndex";
import { useSearchIndexStore } from "../../../search-index/searchIndex.store";
import { useCommandPaletteStore } from "../../commandPalette.store";
import { useGlobalCommandPalette } from "../useGlobalCommandPalette";

const stable = vi.hoisted(() => ({
	documentContext: { getSelectedDocument: () => null },
	paneLayout: { resetLayout: () => {} },
	projectContext: {
		projects: [],
		currentProject: undefined,
		setCurrentProject: () => {},
		previousProject: undefined,
		switchToLastProject: () => {},
	},
	notification: { success: () => {}, error: () => {}, info: () => {}, warning: () => {} },
	recent: { recentDocuments: [] },
	usage: { recordCommandUsage: () => {}, getAllCommandUsage: () => ({}) },
}));

vi.mock("../../../document", () => ({ useDocumentContext: () => stable.documentContext }));
vi.mock("../../../pane", () => ({ usePaneLayout: () => stable.paneLayout }));
vi.mock("../../../project", () => ({ useProjectContext: () => stable.projectContext }));
vi.mock("../../../shared/hooks", () => ({
	useNotification: () => stable.notification,
	useRecentDocuments: () => stable.recent,
}));
vi.mock("../useCommandUsage", () => ({ useCommandUsage: () => stable.usage }));

function seedIndex(count: number) {
	const docs: IndexDoc[] = Array.from({ length: count }, (_, i) => ({
		id: `projects/@work/doc-${i}.json`,
		type: "document",
		title: `doc ${i}`,
		headings: "",
		body: "",
		code: "",
		tags: "",
		projectAlias: "@work",
		updated: "2026-07-01",
	}));
	const index = createMiniSearch();
	index.addAll(docs);
	useSearchIndexStore.setState({
		index,
		docsById: new Map(docs.map((d) => [d.id, d])),
		status: "ready",
	});
}

const docItems = (ids: { id: string; forceMount?: boolean }[]) =>
	ids.filter((c) => c.id.startsWith("doc-"));

describe("useGlobalCommandPalette document items", () => {
	beforeEach(() => {
		seedIndex(500);
		useCommandPaletteStore.setState({ isOpen: false });
	});

	it("builds no document items while closed and only capped search hits when open", () => {
		const { result } = renderHook(() =>
			useGlobalCommandPalette({ onClose: vi.fn(), onNavigate: vi.fn() }),
		);
		expect(docItems(result.current.sortedCommands)).toHaveLength(0);

		act(() => {
			useCommandPaletteStore.setState({ isOpen: true });
		});
		expect(docItems(result.current.sortedCommands)).toHaveLength(0);

		act(() => {
			result.current.onSearchChange("doc 42");
		});
		const hits = docItems(result.current.sortedCommands);
		expect(hits.length).toBeGreaterThanOrEqual(1);
		expect(hits.length).toBeLessThanOrEqual(50);
		expect(hits.every((c) => c.forceMount === true)).toBe(true);
	});
});
