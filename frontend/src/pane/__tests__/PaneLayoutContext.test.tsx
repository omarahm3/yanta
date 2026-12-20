import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it } from "vitest";
import { PaneLayoutProvider } from "../context/PaneLayoutContext";
import { usePaneLayout } from "../hooks/usePaneLayout";
import { getLeafPaths, getLeaves } from "../utils/paneLayoutUtils";

function renderLayout() {
	return renderHook(() => usePaneLayout(), { wrapper: PaneLayoutProvider });
}

describe("PaneLayoutContext open document", () => {
	beforeEach(() => {
		localStorage.clear();
	});

	it("focuses the pane that already holds the document instead of opening a duplicate", () => {
		const { result } = renderLayout();

		act(() => result.current.openDocumentInPane("pane-1", "a"));
		act(() => result.current.splitPane("pane-1", "horizontal"));
		const newPaneId = result.current.activePaneId;
		expect(newPaneId).not.toBe("pane-1");

		act(() => result.current.openDocumentInPane(newPaneId, "a"));

		expect(getLeafPaths(result.current.layout.root)).toEqual(["a"]);
		expect(result.current.activePaneId).toBe("pane-1");
	});

	it("makes the pane that receives a document active", () => {
		const { result } = renderLayout();

		act(() => result.current.splitPane("pane-1", "horizontal"));
		expect(result.current.activePaneId).not.toBe("pane-1");

		act(() => result.current.openDocumentInPane("pane-1", "b"));

		expect(result.current.activePaneId).toBe("pane-1");
		expect(getLeaves(result.current.layout.root).map((l) => l.documentPath)).toEqual(["b", null]);
	});
});
