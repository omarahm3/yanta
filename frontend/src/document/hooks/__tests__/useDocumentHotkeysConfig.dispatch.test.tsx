import { fireEvent, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { HotkeyProvider, useHotkeys } from "../../../hotkeys";
import {
	type UseDocumentHotkeysConfigOptions,
	useDocumentHotkeysConfig,
} from "../useDocumentHotkeysConfig";

vi.mock("@/config/usePreferencesOverrides", () => ({
	useMergedConfig: () => ({
		shortcuts: {
			document: {
				save: { key: "mod+s", description: "Save document" },
				documentSearch: { key: "mod+F", description: "Find in document" },
				documentReplace: { key: "mod+H", description: "Replace in document" },
				exportMd: { key: "mod+e", description: "Export to Markdown" },
				exportPdf: { key: "mod+shift+e", description: "Export to PDF" },
				back: { key: "Escape", description: "Unfocus editor, or go back to dashboard" },
				unfocus: { key: "mod+shift+C", description: "Unfocus editor" },
				focusEditor: { key: "Enter", description: "Focus editor when unfocused" },
				deleteBlock: { key: "ctrl+d", description: "Delete block (Document page)" },
				moveBlockUp: { key: "mod+shift+ArrowUp", description: "Move block up" },
				moveBlockDown: { key: "mod+shift+ArrowDown", description: "Move block down" },
				duplicateBlock: { key: "mod+shift+d", description: "Duplicate block" },
				toggleOutline: { key: "mod+shift+o", description: "Toggle outline" },
			},
		},
	}),
}));

function renderDocumentHotkeys(isActivePane = true) {
	const options: UseDocumentHotkeysConfigOptions = {
		isActivePaneRef: { current: isActivePane },
		isArchived: false,
		error: vi.fn(),
		saveNow: vi.fn(async () => undefined),
		handleExportToMarkdown: vi.fn(async () => undefined),
		handleExportToPDF: vi.fn(async () => undefined),
		handleEscape: vi.fn(),
		handleUnfocus: vi.fn(),
		focusEditor: vi.fn(),
		openFind: vi.fn(),
		openReplace: vi.fn(),
		deleteBlock: vi.fn(),
		moveBlockUp: vi.fn(),
		moveBlockDown: vi.fn(),
		duplicateBlock: vi.fn(),
		toggleOutline: vi.fn(),
		editorRef: { current: null },
	};
	renderHook(() => useHotkeys(useDocumentHotkeysConfig(options)), { wrapper: HotkeyProvider });
	return options;
}

describe("useDocumentHotkeysConfig through the real dispatcher", () => {
	it("saves on ctrl+s", () => {
		const { saveNow } = renderDocumentHotkeys();

		fireEvent.keyDown(document, { key: "s", ctrlKey: true });

		expect(saveNow).toHaveBeenCalledTimes(1);
	});

	it("routes Escape to handleEscape", () => {
		const { handleEscape } = renderDocumentHotkeys();

		fireEvent.keyDown(document, { key: "Escape" });

		expect(handleEscape).toHaveBeenCalledTimes(1);
	});

	it("focuses the editor on Enter from the body", () => {
		const { focusEditor } = renderDocumentHotkeys();

		fireEvent.keyDown(document.body, { key: "Enter" });

		expect(focusEditor).toHaveBeenCalledTimes(1);
	});

	it("ignores ctrl+s in an inactive pane", () => {
		const { saveNow } = renderDocumentHotkeys(false);

		fireEvent.keyDown(document, { key: "s", ctrlKey: true });

		expect(saveNow).not.toHaveBeenCalled();
	});
});
