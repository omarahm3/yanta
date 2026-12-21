import { act, renderHook } from "@testing-library/react";
import type { ReactNode } from "react";
import { beforeEach, describe, expect, it } from "vitest";
import { PaneLayoutProvider, usePaneLayout } from "../../pane";
import { findPane, getLeafPaths, getLeaves } from "../../pane/utils/paneLayoutUtils";
import { ToastProvider } from "../../shared/ui";
import { useAppNavigation } from "../useAppNavigation";

function renderNav() {
	return renderHook(() => ({ nav: useAppNavigation(), pane: usePaneLayout() }), {
		wrapper: ({ children }: { children: ReactNode }) => (
			<ToastProvider>
				<PaneLayoutProvider>{children}</PaneLayoutProvider>
			</ToastProvider>
		),
	});
}

function activeLeafPath(root: Parameters<typeof findPane>[0], paneId: string): string | null {
	const leaf = findPane(root, paneId);
	if (!leaf || leaf.type !== "leaf") throw new Error(`active pane ${paneId} is not a leaf`);
	return leaf.documentPath;
}

describe("useAppNavigation open in split", () => {
	beforeEach(() => {
		localStorage.clear();
		window.history.replaceState(null, "", "/");
	});

	it("splits the current layout and opens the target beside the open document", () => {
		const { result } = renderNav();

		act(() => result.current.nav.onNavigate("document", { documentPath: "a" }));
		act(() => result.current.nav.onNavigate("document", { documentPath: "b", openInSplit: true }));

		const { layout, activePaneId } = result.current.pane;
		expect(getLeafPaths(layout.root)).toEqual(["a", "b"]);
		expect(activeLeafPath(layout.root, activePaneId)).toBe("b");
		expect(result.current.nav.navigationState).toEqual({ documentPath: "b" });
		expect(localStorage.getItem("yanta:lastNavigation:test")).not.toContain("openInSplit");
		expect(window.location.search).not.toContain("openInSplit");
	});

	it("opens in place when the active pane is empty", () => {
		const { result } = renderNav();

		act(() => result.current.nav.onNavigate("document", { documentPath: "b", openInSplit: true }));

		const { layout } = result.current.pane;
		expect(getLeaves(layout.root)).toHaveLength(1);
		expect(getLeafPaths(layout.root)).toEqual(["b"]);
	});
});
