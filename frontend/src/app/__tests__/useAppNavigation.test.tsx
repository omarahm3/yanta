import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useNavHistoryStore } from "../../shared/stores/navHistory.store";
import { useSaveErrorStore } from "../../shared/stores/saveError.store";
import { useSyncStore } from "../../shared/stores/sync.store";
import { useAppNavigation } from "../useAppNavigation";

const loadAndRestoreLayout = vi.fn();
const splitAndOpenDocument = vi.fn();

const notification = { info: vi.fn(), success: vi.fn(), warning: vi.fn(), error: vi.fn() };

vi.mock("../../shared/hooks/useNotification", () => ({
	useNotification: () => notification,
}));

vi.mock("../../pane", () => ({
	usePaneLayout: () => ({ loadAndRestoreLayout, splitAndOpenDocument }),
}));

describe("useAppNavigation", () => {
	beforeEach(() => {
		localStorage.clear();
		window.history.replaceState(null, "", "/");
		useNavHistoryStore.setState({ index: 0, maxIndex: 0 });
		useSaveErrorStore.setState({ errors: new Map(), hasDirtyError: false });
		loadAndRestoreLayout.mockClear();
		splitAndOpenDocument.mockClear();
		for (const fn of Object.values(notification)) fn.mockClear();
		vi.unstubAllEnvs();
	});

	it("restores page and state from the URL", () => {
		window.history.replaceState(null, "", "/?page=journal&date=2026-12-01");
		const { result } = renderHook(() => useAppNavigation());
		expect(result.current.currentPage).toBe("journal");
		expect(result.current.navigationState).toEqual({ date: "2026-12-01" });
	});

	it("rejects a persisted 'test' page outside DEV", () => {
		vi.stubEnv("DEV", false);
		localStorage.setItem("yanta:lastNavigation:test", JSON.stringify({ page: "test" }));
		const { result } = renderHook(() => useAppNavigation());
		expect(result.current.currentPage).toBe("dashboard");
	});

	it("rejects an unknown ?page= value", () => {
		window.history.replaceState(null, "", "/?page=bogus");
		const { result } = renderHook(() => useAppNavigation());
		expect(result.current.currentPage).toBe("dashboard");
	});

	it("navigates on the native-menu yanta:navigate event", () => {
		const { result } = renderHook(() => useAppNavigation());
		act(() => {
			window.dispatchEvent(new CustomEvent("yanta:navigate", { detail: { page: "settings" } }));
		});
		expect(result.current.currentPage).toBe("settings");
		expect(window.history.state.idx).toBe(1);
	});

	it("tracks the history index on popstate", () => {
		const { result } = renderHook(() => useAppNavigation());
		act(() => result.current.onNavigate("settings"));
		act(() => result.current.onNavigate("search"));
		act(() => {
			window.dispatchEvent(
				new PopStateEvent("popstate", { state: { page: "dashboard", state: {}, idx: 1 } }),
			);
		});
		expect(useNavHistoryStore.getState().index).toBe(1);
		expect(result.current.canGoForward).toBe(true);
		expect(result.current.currentPage).toBe("dashboard");
	});

	it("ignores a popstate entry without an app history index", () => {
		const { result } = renderHook(() => useAppNavigation());
		act(() => result.current.onNavigate("settings"));
		act(() => result.current.onNavigate("search"));
		act(() => {
			window.dispatchEvent(new PopStateEvent("popstate", { state: null }));
		});
		expect(useNavHistoryStore.getState().index).toBe(2);
		expect(result.current.canGoBack).toBe(true);
		expect(result.current.currentPage).toBe("search");
	});

	it("restores the pane layout when navigating to a document", () => {
		const { result } = renderHook(() => useAppNavigation());
		act(() => result.current.onNavigate("document", { documentPath: "projects/@w/doc-1.json" }));
		expect(loadAndRestoreLayout).toHaveBeenCalledWith("projects/@w/doc-1.json");
	});

	it("reports a rejected menu sync as an error", async () => {
		const syncNow = vi.fn().mockRejectedValue(new Error("offline"));
		useSyncStore.setState({ syncNow });
		renderHook(() => useAppNavigation());
		await act(async () => {
			window.dispatchEvent(new Event("yanta:sync-now"));
		});
		expect(syncNow).toHaveBeenCalledTimes(1);
		expect(notification.error).toHaveBeenCalledWith("Error: offline");
	});
});
