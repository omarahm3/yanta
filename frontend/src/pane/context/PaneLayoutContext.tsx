import { Events } from "@wailsio/runtime";
import type React from "react";
import { createContext, useCallback, useEffect, useMemo, useReducer, useRef } from "react";
import {
	flushSaveLayout,
	loadLayoutForDocument,
	loadPaneLayout,
	usePanePersistence,
} from "../hooks/usePanePersistence";
import type { PaneLayoutState, SplitDirection } from "../types";
import { createDefaultPaneLayout } from "../types";
import {
	closePane as closePaneUtil,
	findPane,
	getLeaves,
	moveDocumentBetweenPanes as moveDocumentBetweenPanesUtil,
	openDocumentInPane as openDocumentInPaneUtil,
	resizePane as resizePaneUtil,
	splitPane as splitPaneUtil,
	swapPaneDocuments as swapPaneDocumentsUtil,
} from "../utils/paneLayoutUtils";

// --- Action Types ---

type PaneLayoutAction =
	| { type: "SPLIT_PANE"; paneId: string; direction: SplitDirection }
	| { type: "SPLIT_AND_OPEN_DOCUMENT"; direction: SplitDirection; documentPath: string }
	| { type: "CLOSE_PANE"; paneId: string }
	| { type: "RESIZE_PANE"; splitId: string; sizes: [number, number] }
	| { type: "OPEN_DOCUMENT"; paneId: string; documentPath: string | null }
	| { type: "SET_ACTIVE_PANE"; paneId: string }
	| { type: "MOVE_DOCUMENT"; sourcePaneId: string; targetPaneId: string }
	| { type: "SWAP_DOCUMENTS"; paneIdA: string; paneIdB: string }
	| { type: "RESTORE_LAYOUT"; state: PaneLayoutState }
	| { type: "RESET_LAYOUT"; primaryDocumentPath?: string | null };

// --- Reducer ---

function focusLeafHoldingDocument(
	state: PaneLayoutState,
	documentPath: string | null,
	exceptPaneId: string | null,
): PaneLayoutState | null {
	if (documentPath === null) return null;
	const existing = getLeaves(state.root).find(
		(l) => l.documentPath === documentPath && l.id !== exceptPaneId,
	);
	if (!existing) return null;
	return existing.id === state.activePaneId ? state : { ...state, activePaneId: existing.id };
}

function paneLayoutReducer(state: PaneLayoutState, action: PaneLayoutAction): PaneLayoutState {
	switch (action.type) {
		case "SPLIT_PANE": {
			const newRoot = splitPaneUtil(state.root, action.paneId, action.direction);
			if (newRoot === state.root) return state;
			const oldLeafIds = new Set(getLeaves(state.root).map((l) => l.id));
			const newPane = getLeaves(newRoot).find((l) => !oldLeafIds.has(l.id));
			return {
				...state,
				root: newRoot,
				activePaneId: newPane ? newPane.id : state.activePaneId,
			};
		}
		case "SPLIT_AND_OPEN_DOCUMENT": {
			// Split and open the document in the newly created pane in one atomic
			// update, so no follow-up effect can open it in the wrong pane.
			const focused = focusLeafHoldingDocument(state, action.documentPath, null);
			if (focused) return focused;
			const activePane = findPane(state.root, state.activePaneId);
			if (activePane?.type === "leaf" && activePane.documentPath === null) {
				return {
					...state,
					root: openDocumentInPaneUtil(state.root, activePane.id, action.documentPath),
				};
			}
			const splitRoot = splitPaneUtil(state.root, state.activePaneId, action.direction);
			if (splitRoot === state.root) return state;
			const oldLeafIds = new Set(getLeaves(state.root).map((l) => l.id));
			const newPane = getLeaves(splitRoot).find((l) => !oldLeafIds.has(l.id));
			if (!newPane) throw new Error("SPLIT_AND_OPEN_DOCUMENT: split produced no new pane");
			return {
				...state,
				root: openDocumentInPaneUtil(splitRoot, newPane.id, action.documentPath),
				activePaneId: newPane.id,
			};
		}
		case "CLOSE_PANE": {
			const newRoot = closePaneUtil(state.root, action.paneId);
			if (newRoot === state.root) return state;
			const leaves = getLeaves(newRoot);
			const activeStillExists = leaves.some((leaf) => leaf.id === state.activePaneId);
			return {
				...state,
				root: newRoot,
				activePaneId: activeStillExists ? state.activePaneId : leaves[0].id,
			};
		}
		case "RESIZE_PANE": {
			const newRoot = resizePaneUtil(state.root, action.splitId, action.sizes);
			if (newRoot === state.root) return state;
			return { ...state, root: newRoot };
		}
		case "OPEN_DOCUMENT": {
			const focused = focusLeafHoldingDocument(state, action.documentPath, action.paneId);
			if (focused) return focused;
			const newRoot = openDocumentInPaneUtil(state.root, action.paneId, action.documentPath);
			if (newRoot === state.root) return state;
			return { ...state, root: newRoot, activePaneId: action.paneId };
		}
		case "SET_ACTIVE_PANE": {
			if (state.activePaneId === action.paneId) return state;
			const pane = findPane(state.root, action.paneId);
			if (!pane || pane.type !== "leaf") return state;
			return { ...state, activePaneId: action.paneId };
		}
		case "MOVE_DOCUMENT": {
			const newRoot = moveDocumentBetweenPanesUtil(
				state.root,
				action.sourcePaneId,
				action.targetPaneId,
			);
			if (newRoot === state.root) return state;
			return { ...state, root: newRoot };
		}
		case "SWAP_DOCUMENTS": {
			const newRoot = swapPaneDocumentsUtil(state.root, action.paneIdA, action.paneIdB);
			if (newRoot === state.root) return state;
			return { ...state, root: newRoot };
		}
		case "RESTORE_LAYOUT": {
			return action.state;
		}
		case "RESET_LAYOUT": {
			const defaultLayout = createDefaultPaneLayout();
			return {
				...defaultLayout,
				primaryDocumentPath: action.primaryDocumentPath ?? null,
			};
		}
		default:
			return state;
	}
}

// --- Context ---

export interface PaneLayoutContextValue {
	layout: PaneLayoutState;
	activePaneId: string;
	splitPane: (paneId: string, direction: SplitDirection) => void;
	splitAndOpenDocument: (direction: SplitDirection, documentPath: string) => void;
	closePane: (paneId: string) => void;
	resizePane: (splitId: string, sizes: [number, number]) => void;
	openDocumentInPane: (paneId: string, documentPath: string | null) => void;
	setActivePane: (paneId: string) => void;
	moveDocumentBetweenPanes: (sourcePaneId: string, targetPaneId: string) => void;
	swapPaneDocuments: (paneIdA: string, paneIdB: string) => void;
	resetLayout: () => void;
	loadAndRestoreLayout: (docPath: string) => void;
}

export const PaneLayoutContext = createContext<PaneLayoutContextValue | undefined>(undefined);

// --- Provider ---

export const PaneLayoutProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
	const [state, dispatch] = useReducer(paneLayoutReducer, undefined, loadPaneLayout);
	const stateRef = useRef(state);
	stateRef.current = state;

	usePanePersistence(state);

	useEffect(() => {
		return Events.On("yanta/entry/moved", (ev) => {
			const { path, newPath } = ev.data;
			if (!path || !newPath) return;
			for (const leaf of getLeaves(stateRef.current.root)) {
				if (leaf.documentPath === path) {
					dispatch({ type: "OPEN_DOCUMENT", paneId: leaf.id, documentPath: newPath });
				}
			}
		});
	}, []);

	const splitPane = useCallback((paneId: string, direction: SplitDirection) => {
		dispatch({ type: "SPLIT_PANE", paneId, direction });
	}, []);

	const splitAndOpenDocument = useCallback((direction: SplitDirection, documentPath: string) => {
		dispatch({ type: "SPLIT_AND_OPEN_DOCUMENT", direction, documentPath });
	}, []);

	const closePane = useCallback((paneId: string) => {
		dispatch({ type: "CLOSE_PANE", paneId });
	}, []);

	const resizePane = useCallback((splitId: string, sizes: [number, number]) => {
		dispatch({ type: "RESIZE_PANE", splitId, sizes });
	}, []);

	const openDocumentInPane = useCallback((paneId: string, documentPath: string | null) => {
		dispatch({ type: "OPEN_DOCUMENT", paneId, documentPath });
	}, []);

	const setActivePane = useCallback((paneId: string) => {
		dispatch({ type: "SET_ACTIVE_PANE", paneId });
	}, []);

	const moveDocumentBetweenPanes = useCallback((sourcePaneId: string, targetPaneId: string) => {
		dispatch({ type: "MOVE_DOCUMENT", sourcePaneId, targetPaneId });
	}, []);

	const swapPaneDocuments = useCallback((paneIdA: string, paneIdB: string) => {
		dispatch({ type: "SWAP_DOCUMENTS", paneIdA, paneIdB });
	}, []);

	const resetLayout = useCallback(() => {
		dispatch({ type: "RESET_LAYOUT" });
	}, []);

	const loadAndRestoreLayout = useCallback((docPath: string) => {
		flushSaveLayout(stateRef.current);
		const savedLayout = loadLayoutForDocument(docPath);
		if (savedLayout) {
			dispatch({ type: "RESTORE_LAYOUT", state: savedLayout });
		} else {
			dispatch({ type: "RESET_LAYOUT", primaryDocumentPath: docPath });
			dispatch({ type: "OPEN_DOCUMENT", paneId: "pane-1", documentPath: docPath });
		}
	}, []);

	const value = useMemo<PaneLayoutContextValue>(
		() => ({
			layout: state,
			activePaneId: state.activePaneId,
			splitPane,
			splitAndOpenDocument,
			closePane,
			resizePane,
			openDocumentInPane,
			setActivePane,
			moveDocumentBetweenPanes,
			swapPaneDocuments,
			resetLayout,
			loadAndRestoreLayout,
		}),
		[
			state,
			splitPane,
			splitAndOpenDocument,
			closePane,
			resizePane,
			openDocumentInPane,
			setActivePane,
			moveDocumentBetweenPanes,
			swapPaneDocuments,
			resetLayout,
			loadAndRestoreLayout,
		],
	);

	return <PaneLayoutContext.Provider value={value}>{children}</PaneLayoutContext.Provider>;
};
