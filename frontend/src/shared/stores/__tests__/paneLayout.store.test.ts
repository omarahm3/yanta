import { beforeEach, describe, expect, it } from "vitest";
import { createDefaultPaneLayout, type PaneLayoutState } from "../../../pane/types";
import { splitPane } from "../../../pane/utils/paneLayoutUtils";
import { saveLayoutForDocument, usePaneLayoutStore } from "../paneLayout.store";

function splitLayout(): PaneLayoutState {
	const base = createDefaultPaneLayout();
	return { ...base, root: splitPane(base.root, base.activePaneId, "horizontal") };
}

const layoutKeys = () => Object.keys(usePaneLayoutStore.getState().layoutMap.layouts);

describe("paneLayout store", () => {
	beforeEach(() => {
		localStorage.clear();
		usePaneLayoutStore.setState({ layoutMap: { version: 1, layouts: {} } });
	});

	it("caps persisted layouts at 100, evicting the least recently saved", () => {
		const paths = Array.from({ length: 101 }, (_, i) => `projects/@p/doc-${i}.json`);
		for (const path of paths) saveLayoutForDocument(path, splitLayout());

		expect(layoutKeys()).toHaveLength(100);
		expect(layoutKeys()).not.toContain(paths[0]);

		saveLayoutForDocument(paths[1], splitLayout());
		saveLayoutForDocument("projects/@p/doc-extra.json", splitLayout());

		expect(layoutKeys()).toHaveLength(100);
		expect(layoutKeys()).toContain(paths[1]);
		expect(layoutKeys()).not.toContain(paths[2]);
	});

	it("does not persist single-pane layouts and drops a stale split entry", () => {
		const path = "projects/@p/doc.json";
		saveLayoutForDocument(path, splitLayout());
		expect(layoutKeys()).toEqual([path]);

		saveLayoutForDocument(path, createDefaultPaneLayout());

		expect(layoutKeys()).toEqual([]);
	});
});
