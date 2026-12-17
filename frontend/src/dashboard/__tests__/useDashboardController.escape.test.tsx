import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useDialogStore } from "../../shared/stores/dialog.store";
import { useDashboardController } from "../hooks/useDashboardController";

const mockDocs = [
	{ path: "projects/personal/doc-1.json", title: "One", kind: "document", tags: [] },
	{ path: "projects/personal/doc-2.json", title: "Two", kind: "document", tags: [] },
];

vi.mock("../../document", () => ({
	useDocumentContext: () => ({
		documents: mockDocs,
		loadDocuments: vi.fn(),
		isLoading: false,
		selectedIndex: 0,
		setSelectedIndex: vi.fn(),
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

describe("useDashboardController escape gating", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		useDialogStore.getState().reset();
	});

	it("Escape clears selection when no dialog is open", async () => {
		const { result } = renderHook(() => useDashboardController({}));
		await waitFor(() => {
			expect(result.current.documents).toHaveLength(2);
		});

		act(() => {
			result.current.documentList.handleToggleSelection("projects/personal/doc-1.json");
		});
		expect(result.current.documentList.selectedDocuments.size).toBe(1);

		act(() => {
			window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
		});
		expect(result.current.documentList.selectedDocuments.size).toBe(0);
	});

	it("Escape does not clear selection while a dialog is open", async () => {
		const { result } = renderHook(() => useDashboardController({}));
		await waitFor(() => {
			expect(result.current.documents).toHaveLength(2);
		});

		act(() => {
			result.current.documentList.handleToggleSelection("projects/personal/doc-1.json");
		});
		expect(result.current.documentList.selectedDocuments.size).toBe(1);

		act(() => {
			useDialogStore.getState().openDialog();
		});
		act(() => {
			window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
		});
		useDialogStore.getState().reset();

		expect(result.current.documentList.selectedDocuments.size).toBe(1);
	});
});
