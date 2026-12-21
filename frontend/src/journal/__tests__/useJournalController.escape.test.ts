import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useDialogStore } from "../../shared/stores/dialog.store";
import { useJournalController } from "../useJournalController";

vi.mock("../../project", () => ({
	useProjectContext: () => ({
		currentProject: { alias: "personal", name: "Personal" },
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
}));

vi.mock("../../help", () => ({
	useHelp: () => ({
		setPageContext: vi.fn(),
	}),
}));

vi.mock("../../../bindings/yanta/internal/journal/wailsservice", () => ({
	GetActiveEntries: vi.fn(() =>
		Promise.resolve([
			{ id: "entry1", content: "First", tags: [], created: "2026-01-30T09:00:00Z" },
			{ id: "entry2", content: "Second", tags: [], created: "2026-01-30T10:00:00Z" },
		]),
	),
	DeleteEntry: vi.fn(() => Promise.resolve()),
	RestoreEntry: vi.fn(() => Promise.resolve()),
	ListDates: vi.fn(() => Promise.resolve(["2026-01-30"])),
	PromoteToDocument: vi.fn(() => Promise.resolve("path/to/doc")),
}));

describe("useJournalController escape gating", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		useDialogStore.getState().reset();
	});

	it("Escape clears selection when no dialog is open", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));
		await waitFor(() => {
			expect(result.current.entries).toHaveLength(2);
		});

		act(() => {
			result.current.toggleSelection("entry1");
		});
		expect(result.current.selectedIds.size).toBe(1);

		act(() => {
			window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
		});
		expect(result.current.selectedIds.size).toBe(0);
	});

	it("Escape does not clear selection while a dialog is open", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));
		await waitFor(() => {
			expect(result.current.entries).toHaveLength(2);
		});

		act(() => {
			result.current.toggleSelection("entry1");
		});
		expect(result.current.selectedIds.size).toBe(1);

		act(() => {
			useDialogStore.getState().openDialog();
		});
		act(() => {
			window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape" }));
		});
		useDialogStore.getState().reset();

		expect(result.current.selectedIds.size).toBe(1);
	});

	it("Escape already handled by a dialog layer does not clear selection", async () => {
		const { result } = renderHook(() => useJournalController({ onNavigate: vi.fn() }));
		await waitFor(() => {
			expect(result.current.entries).toHaveLength(2);
		});

		act(() => {
			result.current.toggleSelection("entry1");
		});
		expect(result.current.selectedIds.size).toBe(1);

		const handledByLayer = (e: KeyboardEvent) => e.preventDefault();
		window.addEventListener("keydown", handledByLayer, { capture: true });
		act(() => {
			window.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", cancelable: true }));
		});
		window.removeEventListener("keydown", handledByLayer, { capture: true });

		expect(result.current.selectedIds.size).toBe(1);
	});
});
