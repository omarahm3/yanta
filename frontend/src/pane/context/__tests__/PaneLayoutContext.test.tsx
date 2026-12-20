import { act, renderHook } from "@testing-library/react";
import { Events } from "@wailsio/runtime";
import type React from "react";
import { useContext } from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { getLeaves } from "../../utils/paneLayoutUtils";
import { PaneLayoutContext, PaneLayoutProvider } from "../PaneLayoutContext";

const wrapper = ({ children }: { children: React.ReactNode }) => (
	<PaneLayoutProvider>{children}</PaneLayoutProvider>
);

function getEventCallback(eventName: string): (ev: unknown) => void {
	const match = vi.mocked(Events.On).mock.calls.findLast(([name]) => name === eventName);
	if (!match) throw new Error(`No Events.On call found for "${eventName}"`);
	return match[1] as (ev: unknown) => void;
}

describe("PaneLayoutContext entry/moved", () => {
	beforeEach(() => {
		localStorage.clear();
		vi.mocked(Events.On).mockClear();
	});

	it("repoints panes showing the moved document to its new path", () => {
		const { result } = renderHook(() => useContext(PaneLayoutContext), { wrapper });
		const ctx = () => {
			if (!result.current) throw new Error("PaneLayoutContext missing");
			return result.current;
		};

		const paneId = ctx().activePaneId;
		act(() => {
			ctx().openDocumentInPane(paneId, "projects/@a/doc-1.json");
		});

		act(() => {
			getEventCallback("yanta/entry/moved")({
				data: { path: "projects/@a/doc-1.json", newPath: "projects/@b/doc-1.json" },
			});
		});

		const leaf = getLeaves(ctx().layout.root).find((l) => l.id === paneId);
		expect(leaf?.documentPath).toBe("projects/@b/doc-1.json");
	});
});
