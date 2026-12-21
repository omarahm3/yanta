import { type MutableRefObject, useCallback } from "react";
import type { EditorHandle } from "../../editor/types";
import { BackendLogger } from "../../shared/utils/backendLogger";

interface UseDocumentEscapeHandlingProps {
	editorRef: MutableRefObject<EditorHandle | null>;
	onNavigateBack: () => void;
	/** When false (e.g. another pane is active), only blur; do not navigate back. Default true. */
	isActivePane?: boolean;
	isFindOpen: boolean;
	onCloseFind: () => void;
}

interface UseDocumentEscapeHandlingReturn {
	handleEscape: (e: KeyboardEvent) => void;
	handleUnfocus: (e: KeyboardEvent) => void;
}

function blurEditor(editor: EditorHandle): boolean {
	try {
		if (!editor.isFocused()) return false;
		const domEditor = editor.domElement;
		if (domEditor) domEditor.blur();
		return true;
	} catch (err) {
		BackendLogger.warn("[useDocumentEscapeHandling] blurEditor failed:", err);
		return false;
	}
}

export const useDocumentEscapeHandling = ({
	editorRef,
	onNavigateBack,
	isActivePane = true,
	isFindOpen,
	onCloseFind,
}: UseDocumentEscapeHandlingProps): UseDocumentEscapeHandlingReturn => {
	const handleEscape = useCallback(
		(e: KeyboardEvent) => {
			if (isFindOpen) {
				e.preventDefault();
				e.stopPropagation();
				onCloseFind();
				editorRef.current?.focus();
				return;
			}

			const editor = editorRef.current;
			if (!editor) {
				if (isActivePane) {
					e.preventDefault();
					e.stopPropagation();
					onNavigateBack();
				}
				return;
			}

			if (blurEditor(editor)) {
				e.preventDefault();
				e.stopPropagation();
			} else if (isActivePane) {
				e.preventDefault();
				e.stopPropagation();
				onNavigateBack();
			}
		},
		[editorRef, onNavigateBack, isActivePane, isFindOpen, onCloseFind],
	);

	const handleUnfocus = useCallback(
		(e: KeyboardEvent) => {
			e.preventDefault();
			e.stopPropagation();

			const editor = editorRef.current;
			if (editor) blurEditor(editor);
		},
		[editorRef],
	);

	return {
		handleEscape,
		handleUnfocus,
	};
};
