import { Events } from "@wailsio/runtime";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { GetDocumentTags } from "../../../bindings/yanta/internal/tag/service";
import type { CanvasHandle, EditorHandle } from "../../editor/types";
import { useHelp } from "../../help";
import { useUserProgressContext } from "../../onboarding";
import { usePaneLayout } from "../../pane";
import { useProjectContext } from "../../project";
import { useNotification, useRecentDocuments, useSidebarSections } from "../../shared/hooks";
import { DocumentServiceWrapper } from "../../shared/services/DocumentService";
import { useDocumentCommandStore } from "../../shared/stores/documentCommand.store";
import type { NavigationState, PageName } from "../../shared/types";
import type { HotkeyConfig } from "../../shared/types/hotkeys";
import { BackendLogger } from "../../shared/utils/backendLogger";
import type { DocumentContentProps } from "../components/DocumentContent";
import { createEmptyDocument } from "../utils/documentBlockUtils";
import { getSelectedText } from "../utils/editorSelection";
import { useCanvasEscapeSequence } from "./useCanvasEscapeSequence";
import { useDocumentEditor } from "./useDocumentEditor";
import { useDocumentEscapeHandling } from "./useDocumentEscapeHandling";
import { useDocumentExports } from "./useDocumentExports";
import { useDocumentForm } from "./useDocumentForm";
import { useDocumentHotkeysConfig } from "./useDocumentHotkeysConfig";
import { useDocumentInitialization } from "./useDocumentInitialization";
import { useDocumentPersistence } from "./useDocumentPersistence";

export interface DocumentControllerOptions {
	onNavigate?: (page: PageName, state?: NavigationState) => void;
	documentPath?: string;
	initialTitle?: string;
	onRegisterToggleSidebar?: (handler: () => void) => void;
	paneId?: string;
}

export interface DocumentControllerResult {
	isLoading: boolean;
	showError: boolean;
	loadError: string | null;
	reload: () => void;
	sidebarSections: ReturnType<typeof useSidebarSections>;
	contentProps: DocumentContentProps;
	hotkeys: HotkeyConfig[];
	/** The document title from the form state. */
	documentTitle: string;
	/** Used by PaneDocumentView for direct Escape handler (double-ESC → dashboard). */
	escapeHandler: (e: KeyboardEvent) => void;
	/** True when the file was modified externally and the user must choose to reload or keep. */
	hasConflict: boolean;
	/** Accept the external changes and reload the document. */
	onReloadFromDisk: () => void;
	/** Dismiss the conflict banner and keep the current editor content. */
	onKeepMine: () => void;
	/** True when the conflict is the file having been deleted outside the app. */
	isDeletedOnDisk: boolean;
	/** Write the editor content back to the deleted file's path. */
	onRecreate: () => void;
}

export function useDocumentController({
	onNavigate,
	documentPath,
	initialTitle,
	onRegisterToggleSidebar,
	paneId,
}: DocumentControllerOptions): DocumentControllerResult {
	const { currentProject } = useProjectContext();
	const { incrementDocumentsCreated } = useUserProgressContext();
	const { activePaneId } = usePaneLayout();
	const isActivePane = !paneId || activePaneId === paneId;
	const isActivePaneRef = useRef(isActivePane);
	isActivePaneRef.current = isActivePane;
	const { error } = useNotification();
	const { setPageContext } = useHelp();
	const isEditMode = !!documentPath;

	// Set page context for help modal
	useEffect(() => {
		setPageContext([], "Document");
	}, [setPageContext]);

	const initialFormData = useMemo(
		() => (initialTitle ? createEmptyDocument(initialTitle) : undefined),
		[initialTitle],
	);

	const {
		formData,
		formGeneration,
		hasChanges,
		setTitle,
		setBlocks,
		setScene,
		removeTag,
		setTags,
		resetChanges,
		initializeForm,
	} = useDocumentForm(initialFormData);

	const {
		data,
		isLoading,
		loadError,
		reload,
		shouldAutoSave,
		resetAutoSave,
		documentHash,
		refreshHash,
		updateDocumentHash,
	} = useDocumentInitialization({
		documentPath,
		initialTitle,
		initializeForm,
	});

	const [hasConflict, setHasConflict] = useState(false);
	const [isDeletedOnDisk, setIsDeletedOnDisk] = useState(false);

	const { handleEditorReady } = useDocumentEditor();
	const { addRecentDocument } = useRecentDocuments();
	// Live canvas handle, set by the mounted CanvasEditor while this is the active
	// pane and cleared on unmount. Held in a ref because it is consumed imperatively
	// (command-palette export, Escape routing), not on render.
	const canvasHandleRef = useRef<CanvasHandle | null>(null);

	const editorRef = useRef<EditorHandle | null>(null);
	const lastAddedPathRef = useRef<string | null>(null);
	const [hasRestored, setHasRestored] = useState(false);
	const [isRestoring, setIsRestoring] = useState(false);
	const [isEditorReady, setIsEditorReady] = useState(false);
	// Canvas docs render CanvasEditor, not RichEditor, so they never hit the
	// onEditorReady path that flips isEditorReady. Drive it from the canvas handle
	// instead: without this, isInitialized stays false for canvases, autosave
	// never snapshots its baseline (so an untouched canvas reads as dirty and
	// fires a spurious save on close), and saveOnBlur never registers.
	const handleCanvasReady = useCallback((handle: CanvasHandle | null) => {
		canvasHandleRef.current = handle;
		setIsEditorReady(handle !== null);
	}, []);
	const [isFindOpen, setFindOpen] = useState(false);
	const [isReplaceOpen, setReplaceOpen] = useState(false);
	const [isOutlineOpen, setOutlineOpen] = useState(false);
	const lastQueryRef = useRef<string>("");
	// Query to seed once the find bar mounts (it isn't rendered yet when openFind
	// is called while closed, so findBarRef.current is still null at that point).
	const pendingQueryRef = useRef<string | null>(null);
	const findBarRef = useRef<{ setQuery: (q: string) => void; focusInput: () => void } | null>(null);

	const openFind = useCallback(
		(query?: string) => {
			if (isFindOpen) {
				// Find is already open - refocus and optionally seed from selection or passed query
				const editor = editorRef.current;
				if (editor && findBarRef.current) {
					if (query) {
						findBarRef.current.setQuery(query);
						lastQueryRef.current = query;
					} else {
						const selectionText = getSelectedText(editor);
						if (selectionText.trim()) {
							findBarRef.current.setQuery(selectionText);
							lastQueryRef.current = selectionText;
						}
					}
					findBarRef.current.focusInput();
				}
			} else {
				// Defer seeding until the find bar mounts (see effect below).
				if (query) pendingQueryRef.current = query;
				setFindOpen(true);
			}
		},
		[isFindOpen],
	);

	// Apply a query passed to openFind() while the bar was closed, once it mounts.
	useEffect(() => {
		if (isFindOpen && findBarRef.current && pendingQueryRef.current != null) {
			findBarRef.current.setQuery(pendingQueryRef.current);
			lastQueryRef.current = pendingQueryRef.current;
			pendingQueryRef.current = null;
			findBarRef.current.focusInput();
		}
	}, [isFindOpen]);
	const openReplace = useCallback(() => {
		setFindOpen(true);
		setReplaceOpen(true);
	}, []);
	const toggleReplace = useCallback(() => {
		setFindOpen(true);
		setReplaceOpen((prev) => !prev);
	}, []);
	const closeFind = useCallback(() => {
		setFindOpen(false);
		setReplaceOpen(false);
	}, []);

	const handleRefocus = useCallback((seedFromSelection?: boolean) => {
		const editor = editorRef.current;
		if (!editor || !findBarRef.current) return;

		if (seedFromSelection) {
			const selectionText = getSelectedText(editor);
			if (selectionText.trim()) {
				findBarRef.current.setQuery(selectionText);
				lastQueryRef.current = selectionText;
			}
		}
		findBarRef.current.focusInput();
	}, []);
	// Close the find bar when switching to a different document.
	useEffect(() => {
		setFindOpen(false);
		setReplaceOpen(false);
	}, [documentPath]);
	const isArchived = Boolean(data?.deletedAt) && !hasRestored;

	useEffect(() => {
		setHasRestored(false);
		setIsRestoring(false);
		setIsEditorReady(false);
		setHasConflict(false);
		setIsDeletedOnDisk(false);
		lastAddedPathRef.current = null;
	}, [documentPath]);

	useEffect(() => {
		if (!data?.deletedAt) {
			setHasRestored(false);
		}
	}, [data?.deletedAt]);

	const handleEditorReadyWithRef = useCallback(
		(editor: EditorHandle) => {
			editorRef.current = editor;
			if (isActivePaneRef.current) {
				handleEditorReady(editor);
			}
			setIsEditorReady(true);
		},
		[handleEditorReady],
	);

	// Track recently opened documents (guard prevents duplicate calls when deps change)
	useEffect(() => {
		if (!data || !documentPath || isLoading || loadError) return;
		if (lastAddedPathRef.current === documentPath) return;
		lastAddedPathRef.current = documentPath;
		addRecentDocument({
			path: documentPath,
			title: data.title || "Untitled",
			projectAlias: data.projectAlias,
		});
	}, [data, documentPath, isLoading, loadError, addRecentDocument]);

	const { autoSave } = useDocumentPersistence({
		formData,
		hasChanges: isArchived || Boolean(loadError) || hasConflict ? false : hasChanges,
		currentProject,
		documentPath,
		documentProjectAlias: data?.projectAlias,
		isEditMode,
		isLoading: isLoading || Boolean(loadError),
		shouldAutoSave: !isArchived && shouldAutoSave,
		resetChanges,
		onAutoSaveComplete: resetAutoSave,
		isEditorReady,
		onNewDocumentSaved: incrementDocumentsCreated,
		documentHash,
		onConflict: () => setHasConflict(true),
		onSaveComplete: (newHash) => {
			updateDocumentHash(newHash);
			setHasConflict(false);
		},
	});

	const autoSaveRef = useRef(autoSave);
	const isArchivedRef = useRef(isArchived);
	const isLoadingRef = useRef(isLoading);
	const loadErrorRef = useRef(loadError);
	const isEditorReadyRef = useRef(isEditorReady);

	useEffect(() => {
		autoSaveRef.current = autoSave;
		isArchivedRef.current = isArchived;
		isLoadingRef.current = isLoading;
		loadErrorRef.current = loadError;
		isEditorReadyRef.current = isEditorReady;
	});

	const flushUnsaved = useCallback(
		() =>
			autoSaveRef.current.hasUnsavedChanges ? autoSaveRef.current.saveNow(true) : Promise.resolve(),
		[],
	);
	const { handleExportToMarkdown, handleExportToPDF, handleExportCanvasImage } = useDocumentExports({
		documentPath,
		documentTitle: formData.title,
		canvasHandleRef,
		flushUnsaved,
	});

	const saveNowForHotkey = useCallback(async () => {
		if (loadError) {
			error("Document could not be loaded.");
			return;
		}
		if (isLoading || !isEditorReady) {
			error("Document is still loading.");
			return;
		}
		return autoSaveRef.current.saveNow();
	}, [error, loadError, isLoading, isEditorReady]);

	useEffect(() => {
		return () => {
			if (
				autoSaveRef.current.hasUnsavedChanges &&
				!isArchivedRef.current &&
				!isLoadingRef.current &&
				!loadErrorRef.current &&
				isEditorReadyRef.current
			) {
				autoSaveRef.current.saveNow().catch((err) => {
					BackendLogger.error("[Document] Failed to save on unmount:", err);
				});
			}
		};
	}, []);

	const handleCancel = useCallback(() => {
		if (autoSave.hasUnsavedChanges && !isEditMode) {
			return;
		}
		onNavigate?.("dashboard");
	}, [autoSave.hasUnsavedChanges, isEditMode, onNavigate]);

	const { handleEscape, handleUnfocus } = useDocumentEscapeHandling({
		editorRef,
		onNavigateBack: handleCancel,
		isActivePane,
		isFindOpen,
		onCloseFind: closeFind,
	});

	const isCanvas = formData.kind === "canvas";

	const handleCanvasEscape = useCanvasEscapeSequence({
		isActivePaneRef,
		isCanvas,
		onUnfocus: () => canvasHandleRef.current?.blur(),
		onExit: handleCancel,
	});

	const focusEditor = useCallback(() => {
		const editor = editorRef.current;
		if (editor && !editor.isFocused()) {
			editor.focus();
		}
	}, []);

	const deleteBlock = useCallback(() => {
		const editor = editorRef.current;
		if (!editor) return;

		const selection = editor.getSelection();
		if (selection && selection.blocks.length > 0) {
			editor.removeBlocks(selection.blocks);
		} else {
			const cursor = editor.getTextCursorPosition();
			if (cursor?.block) {
				editor.removeBlocks([cursor.block]);
			}
		}
	}, []);

	const moveBlockUp = useCallback(() => {
		const editor = editorRef.current;
		if (!editor) return;
		editor.moveBlocksUp();
	}, []);

	const moveBlockDown = useCallback(() => {
		const editor = editorRef.current;
		if (!editor) return;
		editor.moveBlocksDown();
	}, []);

	const duplicateBlock = useCallback(() => {
		const editor = editorRef.current;
		if (!editor) return;

		const selection = editor.getSelection();
		const cursorBlock = editor.getTextCursorPosition()?.block;
		const blocksToDuplicate =
			selection && selection.blocks.length > 0 ? selection.blocks : cursorBlock ? [cursorBlock] : [];

		if (blocksToDuplicate.length === 0) return;

		// Duplicate by inserting copies after the last block
		const lastBlock = blocksToDuplicate[blocksToDuplicate.length - 1];
		const copies = blocksToDuplicate.map((block) => ({
			...block,
			id: undefined, // Let BlockNote generate new IDs
		}));
		editor.insertBlocks(copies, lastBlock, "after");
	}, []);

	const toggleOutline = useCallback(() => {
		setOutlineOpen((prev) => !prev);
	}, []);

	const hotkeys = useDocumentHotkeysConfig({
		isActivePaneRef,
		isCanvas,
		isArchived,
		error,
		saveNow: saveNowForHotkey,
		handleExportToMarkdown,
		handleExportToPDF,
		handleEscape,
		handleUnfocus,
		focusEditor,
		openFind,
		openReplace,
		deleteBlock,
		moveBlockUp,
		moveBlockDown,
		duplicateBlock,
		toggleOutline,
		editorRef,
	});

	const handleRestore = useCallback(async () => {
		if (!documentPath || isRestoring) {
			return;
		}
		setIsRestoring(true);
		try {
			await DocumentServiceWrapper.restore(documentPath);
			setHasRestored(true);
		} catch (err) {
			const message = err instanceof Error ? err.message : "Failed to restore document";
			error(message);
		} finally {
			setIsRestoring(false);
		}
	}, [documentPath, error, isRestoring]);

	// Register command-palette / global document handlers. Only the active pane
	// registers: the store keeps a single module-level handler per command, so an
	// unconditional register would let the last-mounted pane clobber the focused
	// one — routing Save/Find/Replace/Restore to the wrong document.
	useEffect(() => {
		if (!isActivePane) return;
		const handleSaveRequest = () => {
			if (isArchivedRef.current) {
				error("Restore the document before saving.");
				return;
			}
			if (loadError) {
				error("Document could not be loaded.");
				return;
			}
			autoSaveRef.current.saveNow().catch((err) => {
				BackendLogger.error("[Document] Failed to save from command palette:", err);
				error("Failed to save document");
			});
		};
		const store = useDocumentCommandStore.getState();
		store.registerSaveHandler(handleSaveRequest);
		store.registerFindHandler(openFind);
		store.registerReplaceHandler(openReplace);
		store.registerRestoreHandler(handleRestore);
		store.registerExportImageHandler(handleExportCanvasImage);
		return () => {
			const s = useDocumentCommandStore.getState();
			s.registerSaveHandler(null);
			s.registerFindHandler(null);
			s.registerReplaceHandler(null);
			s.registerRestoreHandler(null);
			s.registerExportImageHandler(null);
		};
	}, [
		error,
		loadError,
		openFind,
		openReplace,
		handleRestore,
		handleExportCanvasImage,
		isActivePane,
	]);

	useEffect(() => {
		const refreshTags = async () => {
			if (!documentPath) return;

			try {
				await refreshHash();
				const currentTags = await GetDocumentTags(documentPath);
				setTags(currentTags);
			} catch (err) {
				BackendLogger.error("Failed to refresh tags:", err);
			}
		};

		const unsubscribeTags = Events.On("yanta/document/tags", (ev) => {
			const data = ev.data as { path?: string };
			if (data?.path === documentPath) {
				refreshTags();
			}
		});

		const unsubscribeExternalChange = Events.On("yanta/entry/external-change", (ev) => {
			const data = ev.data as { path?: string; deleted?: boolean };
			if (data?.path === documentPath) {
				setHasConflict(true);
				setIsDeletedOnDisk(data.deleted === true);
			}
		});

		return () => {
			if (unsubscribeTags) unsubscribeTags();
			if (unsubscribeExternalChange) unsubscribeExternalChange();
		};
	}, [documentPath, setTags, refreshHash]);

	const handleReloadFromDisk = useCallback(async () => {
		if (!documentPath) return;
		try {
			const doc = await DocumentServiceWrapper.get(documentPath);
			initializeForm({
				title: doc.title,
				blocks: doc.blocks,
				tags: doc.tags,
				kind: doc.kind,
				scene: doc.scene,
				assets: doc.assets,
			});
			await refreshHash();
			setHasConflict(false);
		} catch (err) {
			BackendLogger.error("Failed to reload document from disk:", err);
		}
	}, [documentPath, initializeForm, refreshHash]);

	const handleKeepMine = useCallback(async () => {
		await refreshHash();
		setHasConflict(false);
	}, [refreshHash]);

	const documentProjectAlias = data?.projectAlias;
	const handleRecreate = useCallback(async () => {
		try {
			if (!documentPath || !documentProjectAlias) {
				throw new Error("Cannot recreate a document without a path and project");
			}
			await DocumentServiceWrapper.save({
				path: documentPath,
				recreate: true,
				projectAlias: documentProjectAlias,
				title: formData.title,
				blocks: formData.blocks,
				tags: formData.tags,
				kind: formData.kind,
				scene: formData.scene,
				assets: formData.assets,
			});
			await refreshHash();
			setIsDeletedOnDisk(false);
			setHasConflict(false);
		} catch (err) {
			BackendLogger.error("Failed to recreate deleted document:", err);
			error("Failed to recreate document");
		}
	}, [documentPath, documentProjectAlias, formData, refreshHash, error]);

	const sidebarSections = useSidebarSections({
		currentPage: "document",
		onNavigate,
		onOpenDocument: (path) => onNavigate?.("document", { documentPath: path }),
	});

	const contentProps: DocumentContentProps = {
		sidebarSections,
		currentProject,
		documentPath,
		documentProjectAlias: isEditMode ? data?.projectAlias : currentProject?.alias,
		documentTitle: formData.title,
		formData,
		formGeneration,
		isEditMode,
		isLoading,
		isArchived,
		isRestoring,
		autoSave,
		onTitleChange: setTitle,
		onBlocksChange: setBlocks,
		onSceneChange: setScene,
		onTagRemove: removeTag,
		onEditorReady: handleEditorReadyWithRef,
		onCanvasReady: handleCanvasReady,
		onRestore: isArchived ? handleRestore : undefined,
		onRegisterToggleSidebar,
		onNavigate,
		find: {
			isOpen: isFindOpen,
			onClose: closeFind,
			showReplace: isReplaceOpen,
			onToggleReplace: toggleReplace,
			onRefocus: handleRefocus,
		},
		hasConflict,
		onReloadFromDisk: handleReloadFromDisk,
		onKeepMine: handleKeepMine,
		isDeletedOnDisk,
		onRecreate: handleRecreate,
		findBarRef,
		isOutlineOpen,
		onCloseOutline: () => setOutlineOpen(false),
	};

	return {
		isLoading,
		showError: Boolean(loadError && isEditMode),
		loadError,
		reload,
		sidebarSections,
		contentProps,
		hotkeys,
		documentTitle: formData.title,
		escapeHandler: isCanvas ? handleCanvasEscape : handleEscape,
		hasConflict,
		onReloadFromDisk: handleReloadFromDisk,
		onKeepMine: handleKeepMine,
		isDeletedOnDisk,
		onRecreate: handleRecreate,
	};
}
