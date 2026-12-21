import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const { mockGetDocument } = vi.hoisted(() => ({ mockGetDocument: vi.fn() }));

vi.mock("../../services/DocumentService", () => ({ getDocument: mockGetDocument }));

const STORAGE_KEY = "yanta_recent_documents:test";

describe("recentDocuments store validation", () => {
	beforeEach(() => {
		vi.resetModules();
		mockGetDocument.mockReset();
		localStorage.clear();
	});

	afterEach(() => {
		localStorage.clear();
	});

	it("validates stored recents once per hydration, not per hook or reorder, and keeps entries on transient errors", async () => {
		const seeded = [
			{ path: "p/a", title: "A", projectAlias: "p", lastOpened: 2000 },
			{ path: "p/b", title: "B", projectAlias: "p", lastOpened: 1000 },
		];
		localStorage.setItem(STORAGE_KEY, JSON.stringify({ version: 1, documents: seeded }));
		mockGetDocument.mockImplementation((path: string) =>
			path === "p/b"
				? Promise.reject(new Error("timeout"))
				: Promise.resolve({ path, title: "A fresh", deletedAt: undefined }),
		);

		const { useRecentDocuments } = await import("../recentDocuments.store");
		const hooks = [1, 2, 3].map(() => renderHook(() => useRecentDocuments()));

		await waitFor(() => {
			expect(hooks[0].result.current.recentDocuments[0].title).toBe("A fresh");
		});

		act(() => {
			hooks[0].result.current.addRecentDocument({ path: "p/c", title: "C", projectAlias: "p" });
		});
		await act(async () => {
			await new Promise((resolve) => setTimeout(resolve, 0));
		});

		expect(mockGetDocument).toHaveBeenCalledTimes(2);
		expect(hooks[2].result.current.recentDocuments.map((d) => d.path)).toEqual(["p/c", "p/a", "p/b"]);
	});
});
