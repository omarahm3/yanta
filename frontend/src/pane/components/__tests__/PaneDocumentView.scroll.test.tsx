import { act, fireEvent, render } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

const SCROLL_DEBOUNCE_MS = 100;

const paneLayoutStub = vi.hoisted(() => ({ activePaneId: "pane-1" }));

vi.mock("../../../document/hooks/useDocumentController", () => ({
	useDocumentController: () => ({
		isLoading: false,
		showError: false,
		hasConflict: false,
		documentTitle: "Doc",
		hotkeys: [],
		escapeHandler: () => {},
		contentProps: {
			formData: { kind: "document", blocks: [], tags: [] },
			isArchived: false,
			autoSave: {},
		},
	}),
}));
vi.mock("../../../document/components", () => ({
	ConflictBanner: () => null,
	DocumentEditorActions: () => null,
	DocumentEditorForm: () => <div style={{ height: 5000 }} />,
}));
vi.mock("../../../hotkeys", () => ({ useHotkeys: () => {} }));
vi.mock("../../../shared/hooks", () => ({ useEscapeHandler: () => {} }));
vi.mock("@/config/usePreferencesOverrides", () => ({
	useMergedConfig: () => ({ timeouts: { scrollDebounceMs: SCROLL_DEBOUNCE_MS } }),
}));
vi.mock("../PaneHeader", () => ({ PaneHeader: () => null }));
vi.mock("../..", () => ({ usePaneLayout: () => paneLayoutStub }));

import { PaneDocumentView } from "../PaneDocumentView";

function scrollContainer(container: HTMLElement): HTMLElement {
	const el = container.querySelector<HTMLElement>(".overflow-auto");
	if (!el) throw new Error("scroll container not rendered");
	return el;
}

function renderDoc(documentPath: string) {
	const view = render(<PaneDocumentView paneId="pane-1" documentPath={documentPath} />);
	act(() => {
		vi.runOnlyPendingTimers();
	});
	return { ...view, scroller: scrollContainer(view.container) };
}

describe("PaneDocumentView scroll ownership", () => {
	beforeEach(() => {
		vi.useFakeTimers({
			toFake: ["setTimeout", "clearTimeout", "requestAnimationFrame", "cancelAnimationFrame"],
		});
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	it("restores scroll per document, not per pane, without touching layout state", () => {
		const a = renderDoc("p/a-scroll");
		a.scroller.scrollTop = 300;
		fireEvent.scroll(a.scroller);
		act(() => {
			vi.advanceTimersByTime(SCROLL_DEBOUNCE_MS + 1);
		});
		a.unmount();

		const b = renderDoc("p/b-scroll");
		expect(b.scroller.scrollTop).toBe(0);
		b.unmount();

		const aAgain = renderDoc("p/a-scroll");
		expect(aAgain.scroller.scrollTop).toBe(300);
		expect(Object.keys(paneLayoutStub)).toEqual(["activePaneId"]);
	});
});
