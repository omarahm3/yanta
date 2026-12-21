import { act, renderHook, waitFor } from "@testing-library/react";
import { System } from "@wailsio/runtime";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { DeleteEntry, RestoreEntry } from "../../../bindings/yanta/internal/journal/wailsservice";
import { useJournalController } from "../useJournalController";

// Mock project context
vi.mock("../../project", () => ({
	useProjectContext: () => ({
		currentProject: { alias: "personal", name: "Personal" },
	}),
}));

// Mock shared hooks with stable references (avoid infinite re-render loops)
const mockNotify = {
	success: vi.fn(),
	error: vi.fn(),
	info: vi.fn(),
	warning: vi.fn(),
};
vi.mock("../../shared/hooks", () => ({
	useSidebarSections: () => [],
	useNotification: () => mockNotify,
}));

// Mock help hook
vi.mock("../../help", () => ({
	useHelp: () => ({
		setPageContext: vi.fn(),
	}),
}));

// Mock journal service
vi.mock("../../../bindings/yanta/internal/journal/wailsservice", () => ({
	GetActiveEntries: vi.fn(() =>
		Promise.resolve([
			{
				id: "entry1",
				content: "First entry",
				tags: ["tag1"],
				created: "2026-01-30T09:00:00Z",
			},
			{
				id: "entry2",
				content: "Second entry",
				tags: [],
				created: "2026-01-30T10:00:00Z",
			},
			{
				id: "entry3",
				content: "Third entry",
				tags: [],
				created: "2026-01-30T11:00:00Z",
			},
		]),
	),
	DeleteEntry: vi.fn(() => Promise.resolve()),
	RestoreEntry: vi.fn(() => Promise.resolve()),
	UpdateEntry: vi.fn(() => Promise.resolve()),
	ListDates: vi.fn(() => Promise.resolve(["2026-01-30"])),
	PromoteToDocument: vi.fn(() => Promise.resolve("path/to/doc")),
}));

describe("useJournalController", () => {
	beforeEach(() => {
		vi.clearAllMocks();
	});

	it("initializes with entries", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});
	});

	it("highlights next entry with j key handler", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		expect(result.current.highlightedIndex).toBe(0);

		act(() => {
			result.current.highlightNext();
		});

		expect(result.current.highlightedIndex).toBe(1);
	});

	it("highlights previous entry with k key handler", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		// Move to second entry first
		act(() => {
			result.current.setHighlightedIndex(2);
		});

		expect(result.current.highlightedIndex).toBe(2);

		act(() => {
			result.current.highlightPrevious();
		});

		expect(result.current.highlightedIndex).toBe(1);
	});

	it("does not go below 0 when highlighting previous", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		expect(result.current.highlightedIndex).toBe(0);

		act(() => {
			result.current.highlightPrevious();
		});

		expect(result.current.highlightedIndex).toBe(0);
	});

	it("does not go above max when highlighting next", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		// Move to last entry
		act(() => {
			result.current.setHighlightedIndex(2);
		});

		act(() => {
			result.current.highlightNext();
		});

		expect(result.current.highlightedIndex).toBe(2);
	});

	it("toggles selection for highlighted entry", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		expect(result.current.selectedIds.size).toBe(0);

		act(() => {
			result.current.toggleSelection();
		});

		expect(result.current.selectedIds.size).toBe(1);
		expect(result.current.selectedIds.has("entry1")).toBe(true);
	});

	it("toggles selection for specific entry id", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		act(() => {
			result.current.toggleSelection("entry2");
		});

		expect(result.current.selectedIds.size).toBe(1);
		expect(result.current.selectedIds.has("entry2")).toBe(true);
	});

	it("clears selection", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		act(() => {
			result.current.toggleSelection("entry1");
			result.current.toggleSelection("entry2");
		});

		expect(result.current.selectedIds.size).toBe(2);

		act(() => {
			result.current.clearSelection();
		});

		expect(result.current.selectedIds.size).toBe(0);
	});

	it("provides hotkey configs without selectAll and Enter", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		expect(result.current.hotkeys).toBeDefined();
		expect(result.current.hotkeys.length).toBeGreaterThan(0);

		// Verify specific hotkeys exist
		const keys = result.current.hotkeys.map((h) => h.key);
		expect(keys).toContain("j");
		expect(keys).toContain("k");
		expect(keys).toContain("ArrowDown");
		expect(keys).toContain("ArrowUp");
		expect(keys).toContain("Space");
		expect(keys).toContain("mod+D");
		expect(keys).toContain("mod+shift+p");
		expect(keys).toContain("ctrl+n");
		expect(keys).toContain("ctrl+p");
		expect(keys).toContain("ArrowLeft");
		expect(keys).toContain("ArrowRight");

		// Verify removed hotkeys are not present
		expect(keys).not.toContain("mod+A");
		expect(keys).not.toContain("Enter");
	});

	it("updates highlighted index on entry click", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		act(() => {
			result.current.handleEntryClick("entry3");
		});

		expect(result.current.highlightedIndex).toBe(2);
	});

	it("provides status bar data", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		expect(result.current.statusBar.totalEntries).toBe(3);
		expect(result.current.statusBar.currentContext).toBe("personal");
		expect(result.current.statusBar.selectedCount).toBe(0);

		act(() => {
			result.current.toggleSelection();
		});

		expect(result.current.statusBar.selectedCount).toBe(1);
	});

	it("opens confirm dialog when deleting selected entries", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		// Select an entry first
		act(() => {
			result.current.toggleSelection("entry1");
		});

		expect(result.current.confirmDialog.isOpen).toBe(false);

		// Trigger delete
		act(() => {
			result.current.handleDeleteSelected();
		});

		expect(result.current.confirmDialog.isOpen).toBe(true);
		expect(result.current.confirmDialog.title).toBe("Delete Journal Entry");
		expect(result.current.confirmDialog.danger).toBe(true);
	});

	it("deletes on confirm and offers an Undo that restores the entries", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		act(() => {
			result.current.toggleSelection("entry1");
			result.current.toggleSelection("entry2");
		});

		act(() => {
			result.current.handleDeleteSelected();
		});

		// Run the confirm handler (performs the soft-delete).
		await act(async () => {
			await result.current.confirmDialog.onConfirm();
		});

		expect(DeleteEntry).toHaveBeenCalledTimes(2);
		expect(mockNotify.success).toHaveBeenCalledTimes(1);

		// The success toast carries an Undo action.
		const [, options] = mockNotify.success.mock.calls[0];
		expect(options?.action?.label).toBe("Undo");

		// Invoking Undo restores every deleted entry.
		act(() => {
			options.action.onClick();
		});

		await waitFor(() => {
			expect(RestoreEntry).toHaveBeenCalledTimes(2);
		});
	});

	it("notifies when deleting selected entries fails", async () => {
		vi.mocked(DeleteEntry).mockRejectedValueOnce(new Error("entry not found"));
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		act(() => {
			result.current.toggleSelection("entry1");
		});
		act(() => {
			result.current.handleDeleteSelected();
		});
		await act(async () => {
			await result.current.confirmDialog.onConfirm();
		});

		expect(mockNotify.error).toHaveBeenCalledWith("Failed to delete journal entries");
	});

	it("keeps the highlight after an inline edit", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		act(() => {
			result.current.highlightNext();
		});
		act(() => {
			result.current.highlightNext();
		});
		expect(result.current.highlightedIndex).toBe(2);

		await act(async () => {
			await result.current.updateEntry("entry3", "edited", []);
		});

		expect(result.current.entries[2].content).toBe("edited");
		expect(result.current.highlightedIndex).toBe(2);
	});

	it("clarifies recoverability in the delete confirmation message", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		act(() => {
			result.current.toggleSelection("entry1");
		});
		act(() => {
			result.current.handleDeleteSelected();
		});

		expect(result.current.confirmDialog.message.toLowerCase()).toContain("undo");
	});

	it("shows plural message when deleting multiple entries", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		// Select multiple entries
		act(() => {
			result.current.toggleSelection("entry1");
			result.current.toggleSelection("entry2");
		});

		// Trigger delete
		act(() => {
			result.current.handleDeleteSelected();
		});

		expect(result.current.confirmDialog.isOpen).toBe(true);
		expect(result.current.confirmDialog.title).toBe("Delete Journal Entries");
		expect(result.current.confirmDialog.message).toContain("2 journal entries");
	});

	it("does not open dialog when no entries selected", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		// Try to delete with no selection
		act(() => {
			result.current.handleDeleteSelected();
		});

		expect(result.current.confirmDialog.isOpen).toBe(false);
	});

	it("provides confirmDialog state", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		expect(result.current.confirmDialog).toBeDefined();
		expect(result.current.confirmDialog.isOpen).toBe(false);
		expect(result.current.setConfirmDialog).toBeDefined();
	});

	it("returns quickCaptureHint on Windows", async () => {
		vi.mocked(System.IsWindows).mockReturnValueOnce(true);
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		expect(result.current.quickCaptureHint).toBeTruthy();
	});

	it("returns null quickCaptureHint off-Windows", async () => {
		vi.mocked(System.IsWindows).mockReturnValue(false);
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));

		await waitFor(() => {
			expect(result.current.entries).toHaveLength(3);
		});

		expect(result.current.quickCaptureHint).toBeNull();
		vi.mocked(System.IsWindows).mockReturnValue(true);
	});
});
