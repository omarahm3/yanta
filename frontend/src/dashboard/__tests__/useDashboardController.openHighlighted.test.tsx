import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DocumentServiceWrapper } from "../../shared/services/DocumentService";
import { useSidebarStateStore } from "../../shared/stores/sidebarState.store";
import { useDashboardController } from "../hooks/useDashboardController";

// Backend order deliberately differs from the default sort (updated desc), so
// sorted display position N must NOT resolve to raw index N.
const mockDocs = [
	{
		path: "projects/personal/season.json",
		title: "Season list",
		kind: "document",
		tags: [],
		updated: "2026-12-15T10:00:00Z",
		created: "2026-12-15T09:00:00Z",
	},
	{
		path: "projects/personal/prompts.json",
		title: "Prompts",
		kind: "document",
		tags: [],
		updated: "2026-12-17T10:00:00Z",
		created: "2026-12-14T09:00:00Z",
	},
];

let mockSelectedIndex = 0;

vi.mock("../../document", () => ({
	useDocumentContext: () => ({
		documents: mockDocs,
		loadDocuments: vi.fn(),
		isLoading: false,
		selectedIndex: mockSelectedIndex,
		setSelectedIndex: (v: number) => {
			mockSelectedIndex = v;
		},
		selectNext: vi.fn(),
		selectPrevious: vi.fn(),
	}),
}));

vi.mock("../../project", () => ({
	useProjectContext: () => ({
		currentProject: { alias: "personal", name: "Personal" },
		isLoading: false,
		projects: [{ alias: "personal", name: "Personal" }],
		archivedProjects: [],
		loadProjects: vi.fn(),
	}),
}));

vi.mock("../../help", () => ({
	useHelp: () => ({
		setPageContext: vi.fn(),
	}),
}));

vi.mock("../../shared/hooks", () => ({
	useSidebarSections: () => [],
	useNotification: () => ({
		success: vi.fn(),
		error: vi.fn(),
		info: vi.fn(),
		warning: vi.fn(),
	}),
	useRecentDocuments: () => ({
		removeRecentDocument: vi.fn(),
	}),
}));

vi.mock("@/config/usePreferencesOverrides", () => ({
	useMergedConfig: () => ({
		shortcuts: {
			dashboard: {
				newDocument: { key: "mod+N", description: "" },
				toggleArchived: { key: "mod+shift+A", description: "" },
				permanentDelete: { key: "mod+shift+D", description: "" },
				toggleSelection: { key: "Space", description: "" },
				openHighlighted: { key: "Enter", description: "" },
				highlightNext: { key: "j", description: "" },
				highlightPrev: { key: "k", description: "" },
				navigateDown: { key: "ArrowDown", description: "" },
				navigateUp: { key: "ArrowUp", description: "" },
				move: { key: "mod+M", description: "" },
				archive: { key: "mod+D", description: "" },
				restore: { key: "mod+U", description: "" },
				exportMd: { key: "mod+E", description: "" },
				exportPdf: { key: "mod+shift+E", description: "" },
				togglePin: { key: "mod+shift+P", description: "" },
			},
		},
	}),
}));

vi.mock("../../shared/services/DocumentService", () => ({
	DocumentServiceWrapper: {
		save: vi.fn(),
		list: vi.fn(() => Promise.resolve(mockDocs)),
	},
}));

vi.mock("../../../bindings/yanta/internal/commandline/documentcommands", () => ({
	ParseWithContext: vi.fn(() => Promise.resolve({ context: "global" })),
}));

vi.mock("../../../bindings/yanta/internal/document/service", () => ({
	Restore: vi.fn(),
	SoftDelete: vi.fn(),
}));

vi.mock("../../../bindings/yanta/internal/project/service", () => ({
	Create: vi.fn(),
}));

describe("useDashboardController open-highlighted with sort", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		mockSelectedIndex = 0;
	});

	it("opens the document at the sorted highlight position", () => {
		const onNavigate = vi.fn();
		const { result, rerender } = renderHook(() => useDashboardController({ onNavigate }));

		// Default sort is updated desc: Prompts (12-17) first, Season list (12-15) second.
		mockSelectedIndex = 1;
		rerender();

		act(() => {
			const enterHotkey = result.current.hotkeys.find((h) => h.key === "Enter");
			expect(enterHotkey).toBeDefined();
			enterHotkey?.handler(new KeyboardEvent("keydown", { key: "Enter" }));
		});

		expect(onNavigate).toHaveBeenCalledWith("document", {
			documentPath: "projects/personal/season.json",
		});
	});

	it("ignores a second new-document request while the first save is in flight", async () => {
		let resolveSave: (path: string) => void = () => {};
		vi.mocked(DocumentServiceWrapper.save).mockImplementation(
			() =>
				new Promise<string>((resolve) => {
					resolveSave = resolve;
				}),
		);
		const { result } = renderHook(() => useDashboardController({ onNavigate: vi.fn() }));

		let first: Promise<void> = Promise.resolve();
		act(() => {
			first = result.current.handleNewDocument();
			void result.current.handleNewDocument();
		});
		expect(DocumentServiceWrapper.save).toHaveBeenCalledTimes(1);

		await act(async () => {
			resolveSave("projects/personal/new.json");
			await first;
		});
		act(() => {
			void result.current.handleNewDocument();
		});
		expect(DocumentServiceWrapper.save).toHaveBeenCalledTimes(2);
	});

	it("toggles the sidebar pin for the highlighted document on mod+shift+P", () => {
		useSidebarStateStore.setState({ pinnedDocuments: [] });
		const { result, rerender } = renderHook(() => useDashboardController({ onNavigate: vi.fn() }));
		mockSelectedIndex = 1;
		rerender();

		const pressTogglePin = () =>
			act(() => {
				const hotkey = result.current.hotkeys.find((h) => h.key === "mod+shift+P");
				if (!hotkey) throw new Error("togglePin hotkey not registered");
				hotkey.handler(new KeyboardEvent("keydown", { key: "P", ctrlKey: true, shiftKey: true }));
			});

		pressTogglePin();
		expect(useSidebarStateStore.getState().pinnedDocuments).toEqual([
			expect.objectContaining({ path: "projects/personal/season.json" }),
		]);

		pressTogglePin();
		expect(useSidebarStateStore.getState().pinnedDocuments).toEqual([]);
	});
});
