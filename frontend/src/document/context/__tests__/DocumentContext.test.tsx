import { act, renderHook, waitFor } from "@testing-library/react";
import { Events } from "@wailsio/runtime";
import type React from "react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { TIMEOUTS } from "../../../config/timeouts";
import { DocumentProvider, useDocumentContext } from "../DocumentContext";

const listByProject = vi.fn(
	(_alias: string, _includeArchived?: boolean, _limit?: number): Promise<unknown[]> =>
		Promise.resolve([]),
);

vi.mock("../../../shared/services/DocumentService", () => ({
	DocumentServiceWrapper: {
		listByProject: (alias: string, includeArchived?: boolean, limit?: number) =>
			listByProject(alias, includeArchived, limit),
	},
}));

const wrapper = ({ children }: { children: React.ReactNode }) => (
	<DocumentProvider>{children}</DocumentProvider>
);

describe("DocumentContext refresh", () => {
	beforeEach(() => {
		listByProject.mockClear();
	});

	it("refreshDocuments preserves the archived filter from the last load", async () => {
		const { result } = renderHook(() => useDocumentContext(), { wrapper });

		// Enter the archived view.
		await act(async () => {
			await result.current.loadDocuments("proj", true);
		});
		expect(listByProject).toHaveBeenLastCalledWith("proj", true, 0);

		// An event-driven refresh must keep includeArchived=true, not drop to active-only.
		listByProject.mockClear();
		await act(async () => {
			await result.current.refreshDocuments();
		});
		await waitFor(() => expect(listByProject).toHaveBeenCalledWith("proj", true, 0));
	});

	it("refreshDocuments uses active-only after leaving the archived view", async () => {
		const { result } = renderHook(() => useDocumentContext(), { wrapper });

		await act(async () => {
			await result.current.loadDocuments("proj", true);
		});
		await act(async () => {
			await result.current.loadDocuments("proj", false);
		});

		listByProject.mockClear();
		await act(async () => {
			await result.current.refreshDocuments();
		});
		await waitFor(() => expect(listByProject).toHaveBeenCalledWith("proj", false, 0));
	});
});

describe("DocumentContext race guard (MRG-378)", () => {
	beforeEach(() => {
		listByProject.mockClear();
	});

	it("discards stale responses when project-switch calls overlap", async () => {
		const docA = [{ id: "a", title: "Doc A", path: "/a", createdAt: "", updatedAt: "" }];
		const docB = [{ id: "b", title: "Doc B", path: "/b", createdAt: "", updatedAt: "" }];

		let resolveA: (docs: typeof docA) => void;
		let resolveB: (docs: typeof docB) => void;
		const promiseA = new Promise<typeof docA>((r) => {
			resolveA = r;
		});
		const promiseB = new Promise<typeof docB>((r) => {
			resolveB = r;
		});

		listByProject.mockReturnValueOnce(promiseA).mockReturnValueOnce(promiseB);

		const { result } = renderHook(() => useDocumentContext(), { wrapper });

		// Fire two loads without awaiting — simulates rapid project switching.
		let loadAPromise: Promise<void> = Promise.resolve();
		let loadBPromise: Promise<void> = Promise.resolve();
		await act(async () => {
			loadAPromise = result.current.loadDocuments("projA", false);
			loadBPromise = result.current.loadDocuments("projB", false);
		});

		// Resolve B (latest) first, then A (stale).
		await act(async () => {
			resolveB?.(docB);
			await loadBPromise;
		});
		expect(result.current.documents).toEqual(docB);

		await act(async () => {
			resolveA?.(docA);
			await loadAPromise;
		});
		// A's response must be discarded — B's docs should still be shown.
		expect(result.current.documents).toEqual(docB);
	});
});

describe("DocumentContext full list and quiet refresh", () => {
	beforeEach(() => {
		listByProject.mockReset();
		listByProject.mockImplementation(() => Promise.resolve([]));
	});

	it("loadDocuments requests the full list (limit 0)", async () => {
		const { result } = renderHook(() => useDocumentContext(), { wrapper });

		await act(async () => {
			await result.current.loadDocuments("proj", false);
		});

		expect(listByProject).toHaveBeenLastCalledWith("proj", false, 0);
	});

	it("refreshDocuments does not flip isLoading", async () => {
		const { result } = renderHook(() => useDocumentContext(), { wrapper });
		await act(async () => {
			await result.current.loadDocuments("proj", false);
		});

		let resolveRefresh: (docs: unknown[]) => void = () => {};
		listByProject.mockReturnValueOnce(
			new Promise<unknown[]>((r) => {
				resolveRefresh = r;
			}),
		);

		let refreshPromise: Promise<void> = Promise.resolve();
		act(() => {
			refreshPromise = result.current.refreshDocuments();
		});
		expect(result.current.isLoading).toBe(false);

		await act(async () => {
			resolveRefresh([]);
			await refreshPromise;
		});
		expect(result.current.isLoading).toBe(false);
	});
});

describe("DocumentContext load failure", () => {
	beforeEach(() => {
		listByProject.mockReset();
	});

	it("clears the previous project's documents and exposes the error", async () => {
		const docA = [{ id: "a", title: "Doc A", path: "/a", createdAt: "", updatedAt: "" }];
		listByProject.mockResolvedValueOnce(docA).mockRejectedValueOnce(new Error("list failed"));

		const { result } = renderHook(() => useDocumentContext(), { wrapper });

		await act(async () => {
			await result.current.loadDocuments("a", false);
		});
		expect(result.current.documents).toEqual(docA);

		await act(async () => {
			await result.current.loadDocuments("b", false);
		});
		expect(result.current.documents).toEqual([]);
		expect(result.current.error).toBe("list failed");
	});
});

describe("DocumentContext external-change refresh", () => {
	beforeEach(() => {
		listByProject.mockReset();
		listByProject.mockImplementation(() => Promise.resolve([]));
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	it("coalesces a burst of external-change events into one refresh", async () => {
		const { result } = renderHook(() => useDocumentContext(), { wrapper });
		await act(async () => {
			await result.current.loadDocuments("proj", false);
		});

		const calls = vi.mocked(Events.On).mock.calls as unknown as [string, () => void][];
		const handler = calls.filter(([name]) => name === "yanta/entry/external-change").at(-1)?.[1];
		if (!handler) throw new Error("external-change listener not registered");

		vi.useFakeTimers();
		listByProject.mockClear();
		act(() => {
			for (let i = 0; i < 100; i++) handler();
		});
		expect(listByProject).not.toHaveBeenCalled();

		await act(async () => {
			vi.advanceTimersByTime(TIMEOUTS.externalChangeRefreshDebounceMs);
		});
		expect(listByProject).toHaveBeenCalledTimes(1);
	});
});
