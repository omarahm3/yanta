import type { BlockNoteEditor } from "@blocknote/core";
import { renderHook } from "@testing-library/react";
import type { MutableRefObject } from "react";
import { describe, expect, it, vi } from "vitest";
import { useDocumentEscapeHandling } from "../useDocumentEscapeHandling";

function createMockEditor(focused: boolean) {
	const blurFn = vi.fn();
	const focusFn = vi.fn();
	return {
		editor: {
			isFocused: () => focused,
			focus: focusFn,
			domElement: { blur: blurFn },
		},
		blurFn,
		focusFn,
	};
}

function toEditorRef(
	editor: ReturnType<typeof createMockEditor>["editor"],
): MutableRefObject<BlockNoteEditor | null> {
	return { current: editor as unknown as BlockNoteEditor };
}

const findClosed = { isFindOpen: false, onCloseFind: () => {} };

describe("useDocumentEscapeHandling", () => {
	it("closes find instead of navigating back when find is open", () => {
		const { editor, focusFn } = createMockEditor(false);
		const editorRef = toEditorRef(editor);
		const onNavigateBack = vi.fn();
		const onCloseFind = vi.fn();

		const { result } = renderHook(() =>
			useDocumentEscapeHandling({ editorRef, onNavigateBack, isFindOpen: true, onCloseFind }),
		);

		const event = new KeyboardEvent("keydown", { key: "Escape", cancelable: true });
		result.current.handleEscape(event);

		expect(onCloseFind).toHaveBeenCalledTimes(1);
		expect(focusFn).toHaveBeenCalledTimes(1);
		expect(onNavigateBack).not.toHaveBeenCalled();
		expect(event.defaultPrevented).toBe(true);
	});

	it("blurs focused editor on escape (does not navigate back)", () => {
		const { editor, blurFn } = createMockEditor(true);
		const editorRef = toEditorRef(editor);
		const onNavigateBack = vi.fn();

		const { result } = renderHook(() =>
			useDocumentEscapeHandling({ editorRef, onNavigateBack, ...findClosed }),
		);

		const event = new KeyboardEvent("keydown", { key: "Escape" });
		result.current.handleEscape(event);

		expect(blurFn).toHaveBeenCalled();
		expect(onNavigateBack).not.toHaveBeenCalled();
	});

	it("navigates back when editor is not focused", () => {
		const { editor } = createMockEditor(false);
		const editorRef = toEditorRef(editor);
		const onNavigateBack = vi.fn();

		const { result } = renderHook(() =>
			useDocumentEscapeHandling({ editorRef, onNavigateBack, ...findClosed }),
		);

		const event = new KeyboardEvent("keydown", { key: "Escape" });
		result.current.handleEscape(event);

		expect(onNavigateBack).toHaveBeenCalled();
	});

	it("does not navigate back when isActivePane is false", () => {
		const { editor } = createMockEditor(false);
		const editorRef = toEditorRef(editor);
		const onNavigateBack = vi.fn();

		const { result } = renderHook(() =>
			useDocumentEscapeHandling({ editorRef, onNavigateBack, isActivePane: false, ...findClosed }),
		);

		const event = new KeyboardEvent("keydown", { key: "Escape" });
		result.current.handleEscape(event);

		expect(onNavigateBack).not.toHaveBeenCalled();
	});

	it("still blurs editor when isActivePane is false and editor is focused", () => {
		const { editor, blurFn } = createMockEditor(true);
		const editorRef = toEditorRef(editor);
		const onNavigateBack = vi.fn();

		const { result } = renderHook(() =>
			useDocumentEscapeHandling({ editorRef, onNavigateBack, isActivePane: false, ...findClosed }),
		);

		const event = new KeyboardEvent("keydown", { key: "Escape" });
		result.current.handleEscape(event);

		expect(blurFn).toHaveBeenCalled();
		expect(onNavigateBack).not.toHaveBeenCalled();
	});

	it("handleUnfocus blurs editor without navigating back", () => {
		const { editor, blurFn } = createMockEditor(true);
		const editorRef = toEditorRef(editor);
		const onNavigateBack = vi.fn();

		const { result } = renderHook(() =>
			useDocumentEscapeHandling({ editorRef, onNavigateBack, ...findClosed }),
		);

		const event = new KeyboardEvent("keydown", { key: "c", ctrlKey: true });
		result.current.handleUnfocus(event);

		expect(blurFn).toHaveBeenCalled();
		expect(onNavigateBack).not.toHaveBeenCalled();
	});

	it("navigates back when editor ref is null and pane is active", () => {
		const editorRef = { current: null };
		const onNavigateBack = vi.fn();

		const { result } = renderHook(() =>
			useDocumentEscapeHandling({ editorRef, onNavigateBack, ...findClosed }),
		);

		const event = new KeyboardEvent("keydown", { key: "Escape" });
		result.current.handleEscape(event);

		expect(onNavigateBack).toHaveBeenCalled();
	});

	it("does not navigate when editor ref is null and pane is inactive", () => {
		const editorRef = { current: null };
		const onNavigateBack = vi.fn();

		const { result } = renderHook(() =>
			useDocumentEscapeHandling({ editorRef, onNavigateBack, isActivePane: false, ...findClosed }),
		);

		const event = new KeyboardEvent("keydown", { key: "Escape" });
		result.current.handleEscape(event);

		expect(onNavigateBack).not.toHaveBeenCalled();
	});
});
