import { renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";

const mockState = vi.hoisted(() => ({
	commandLineEnabled: false,
	setPageContext: vi.fn(),
}));

vi.mock("../../help", () => ({
	useHelp: () => ({
		setPageContext: mockState.setPageContext,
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

vi.mock("../../../../bindings/yanta/internal/system/service", () => ({
	IsCommandLineEnabled: () => Promise.resolve(mockState.commandLineEnabled),
}));

vi.mock("../../document", () => ({
	useDocumentContext: () => ({
		documents: [],
		loadDocuments: vi.fn(),
		isLoading: false,
		selectedIndex: 0,
		setSelectedIndex: vi.fn(),
		selectNext: vi.fn(),
		selectPrevious: vi.fn(),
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
	DocumentServiceWrapper: { save: vi.fn(), list: vi.fn(() => Promise.resolve([])) },
}));

vi.mock("../../../../../bindings/yanta/internal/commandline/documentcommands", () => ({
	ParseWithContext: vi.fn(() => Promise.resolve({ context: "global" })),
}));

vi.mock("../../../../../bindings/yanta/internal/document/service", () => ({
	Restore: vi.fn(),
	SoftDelete: vi.fn(),
}));

vi.mock("../../../../../bindings/yanta/internal/project/service", () => ({
	Create: vi.fn(),
}));

import { useDashboardController } from "../hooks/useDashboardController";

describe("dashboard help commands gating", () => {
	beforeEach(() => {
		mockState.setPageContext.mockClear();
	});

	it("registers no page commands when the command-line flag is off", async () => {
		mockState.commandLineEnabled = false;
		renderHook(() => useDashboardController({}));
		await waitFor(() => {
			expect(mockState.setPageContext).toHaveBeenCalled();
		});
		const lastCall = mockState.setPageContext.mock.calls.at(-1);
		expect(lastCall?.[0]).toHaveLength(0);
	});

	it("registers the command-line help commands when the flag is on", async () => {
		mockState.commandLineEnabled = true;
		renderHook(() => useDashboardController({}));
		await waitFor(() => {
			const lastCall = mockState.setPageContext.mock.calls.at(-1);
			expect((lastCall?.[0] ?? []).length).toBeGreaterThan(0);
		});
	});
});
