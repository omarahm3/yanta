import { System } from "@wailsio/runtime";
import { useCallback, useEffect, useRef, useState } from "react";
import { ListDates } from "../../bindings/yanta/internal/journal/wailsservice";
import { formatShortcutKeyForDisplay } from "../config/shortcuts";
import { useMergedConfig } from "../config/usePreferencesOverrides";
import { useHelp } from "../help";
import { useProjectContext } from "../project";
import { useNotification, useSidebarSections } from "../shared/hooks";
import { useDialogStore } from "../shared/stores/dialog.store";
import type { NavigationState, PageName } from "../shared/types";
import type { HotkeyConfig } from "../shared/types/hotkeys";
import { BackendLogger } from "../shared/utils/backendLogger";
import { addDaysLocalString } from "../shared/utils/date";
import type { JournalEntryData } from "./JournalEntry";
import { useJournal } from "./useJournal";
import {
	type ConfirmDialogState,
	type PromoteDialogState,
	useJournalDialogs,
} from "./useJournalDialogs";
import { useJournalHotkeysConfig } from "./useJournalHotkeysConfig";

export type { ConfirmDialogState, PromoteDialogState } from "./useJournalDialogs";

const helpCommands = [
	{
		command: "j / ↓",
		description: "Navigate to next entry",
	},
	{
		command: "k / ↑",
		description: "Navigate to previous entry",
	},
	{
		command: "Space",
		description: "Select/deselect highlighted entry",
	},
	{
		command: "Escape",
		description: "Clear selection",
	},
	{
		command: "Ctrl+D",
		description: "Delete selected entries",
	},
	{
		command: "Ctrl+Shift+P",
		description: "Promote selected entries to document",
	},
	{
		command: "Ctrl+N / →",
		description: "Next day",
	},
	{
		command: "Ctrl+P / ←",
		description: "Previous day",
	},
];

export interface JournalControllerOptions {
	onNavigate?: (page: PageName, state?: NavigationState) => void;
	initialDate?: string;
}

export interface JournalControllerResult {
	// Data
	entries: JournalEntryData[];
	isLoading: boolean;
	error: string | null;
	isEmpty: boolean;
	projectAlias: string;
	date: string;
	datesWithEntries: string[];

	// Navigation
	highlightedIndex: number;
	setHighlightedIndex: (index: number) => void;
	highlightNext: () => void;
	highlightPrevious: () => void;

	// Selection
	selectedIds: Set<string>;
	toggleSelection: (id?: string) => void;
	clearSelection: () => void;

	// Actions
	setDate: (date: string) => void;
	handleEntryClick: (id: string) => void;
	handleDeleteSelected: () => void;
	handlePromoteSelected: () => Promise<void>;
	updateEntry: (id: string, content: string, tags: string[]) => Promise<void>;
	addEntry: (rawText: string) => Promise<void>;
	/** Formatted Quick Capture hotkey, shown on the in-page add affordance. Null off-Windows (global hotkey is a no-op there). */
	quickCaptureHint: string | null;

	// UI
	sidebarSections: ReturnType<typeof useSidebarSections>;
	hotkeys: HotkeyConfig[];
	confirmDialog: ConfirmDialogState;
	setConfirmDialog: React.Dispatch<React.SetStateAction<ConfirmDialogState>>;
	promoteDialog: PromoteDialogState;
	setPromoteDialog: React.Dispatch<React.SetStateAction<PromoteDialogState>>;
	handleConfirmPromote: () => Promise<void>;
	statusBar: {
		totalEntries: number;
		currentContext: string;
		selectedCount: number;
	};
}

export function useJournalController({
	onNavigate,
	initialDate,
}: JournalControllerOptions): JournalControllerResult {
	const { currentProject, projects } = useProjectContext();
	const projectAlias = currentProject?.alias || "@personal";
	const { setPageContext } = useHelp();
	const { error: notifyError, success: notifySuccess } = useNotification();
	const { shortcuts } = useMergedConfig();
	const quickCaptureHint: string | null = System.IsWindows()
		? formatShortcutKeyForDisplay(shortcuts.quickCapture.default.key)
		: null;

	const [datesWithEntries, setDatesWithEntries] = useState<string[]>([]);
	const [highlightedIndex, setHighlightedIndex] = useState(0);

	const { confirmDialog, setConfirmDialog, promoteDialog, setPromoteDialog } = useJournalDialogs();

	const {
		entries,
		isLoading,
		error,
		isEmpty,
		selectedIds,
		date,
		setDate,
		deleteEntry,
		restoreEntries,
		updateEntry,
		addEntry,
		promoteToDocument,
		toggleSelection: toggleSelectionById,
		clearSelection,
	} = useJournal({ projectAlias, date: initialDate });

	// Set help context for Journal page
	useEffect(() => {
		setPageContext(helpCommands, "Journal");
	}, [setPageContext]);

	// Refs for hotkey handlers (to avoid stale closures)
	const entriesRef = useRef(entries);
	const entriesByIdRef = useRef(new Map<string, number>());
	const highlightedIndexRef = useRef(highlightedIndex);
	const selectedIdsRef = useRef(selectedIds);

	useEffect(() => {
		entriesRef.current = entries;
		const byId = new Map<string, number>();
		for (let i = 0; i < entries.length; i++) {
			byId.set(entries[i].id, i);
		}
		entriesByIdRef.current = byId;
		highlightedIndexRef.current = highlightedIndex;
		selectedIdsRef.current = selectedIds;
	}, [entries, highlightedIndex, selectedIds]);

	// Load dates with entries for calendar highlighting
	useEffect(() => {
		const loadDates = async () => {
			try {
				const dates = await ListDates(projectAlias, 0, 0);
				setDatesWithEntries(dates as string[]);
			} catch (err) {
				BackendLogger.error("Failed to load dates:", err);
				notifyError("Failed to load journal dates");
			}
		};
		loadDates();
	}, [projectAlias, notifyError]);

	// Reset highlighted index when entries change
	useEffect(() => {
		setHighlightedIndex(0);
	}, [entries]);

	const sidebarSections = useSidebarSections({
		currentPage: "journal",
		onNavigate: (page) => onNavigate?.(page),
		onOpenDocument: (path) => onNavigate?.("document", { documentPath: path }),
	});

	// Navigation
	const highlightNext = useCallback(() => {
		setHighlightedIndex((prev) => {
			const max = entriesRef.current.length - 1;
			return prev < max ? prev + 1 : prev;
		});
	}, []);

	const highlightPrevious = useCallback(() => {
		setHighlightedIndex((prev) => (prev > 0 ? prev - 1 : 0));
	}, []);

	// Toggle selection (uses highlighted if no id provided)
	const toggleSelection = useCallback(
		(id?: string) => {
			let targetId = id;
			if (!targetId) {
				const entry = entriesRef.current[highlightedIndexRef.current];
				if (entry) {
					targetId = entry.id;
				}
			}
			if (targetId) {
				toggleSelectionById(targetId);
			}
		},
		[toggleSelectionById],
	);

	// Entry click handler (O(1) lookup via Map)
	const handleEntryClick = useCallback((id: string) => {
		const index = entriesByIdRef.current.get(id);
		if (index !== undefined) {
			setHighlightedIndex(index);
		}
	}, []);

	// Delete selected entries with confirmation
	const handleDeleteSelected = useCallback(() => {
		const ids = Array.from(selectedIdsRef.current);
		if (ids.length === 0) return;

		const count = ids.length;
		const message =
			count === 1
				? "Delete this journal entry? You can undo right after, or restore it later."
				: `Delete ${count} journal entries? You can undo right after, or restore them later.`;

		setConfirmDialog({
			isOpen: true,
			title: count === 1 ? "Delete Journal Entry" : "Delete Journal Entries",
			message,
			danger: true,
			onConfirm: async () => {
				try {
					for (const id of ids) {
						await deleteEntry(id);
					}
					clearSelection();
					notifySuccess(count === 1 ? "Entry deleted" : `${count} entries deleted`, {
						action: {
							label: "Undo",
							onClick: () => {
								void restoreEntries(ids);
							},
						},
					});
				} catch (err) {
					BackendLogger.error("Failed to delete entries:", err);
				} finally {
					setConfirmDialog((prev) => ({ ...prev, isOpen: false }));
				}
			},
		});
	}, [deleteEntry, restoreEntries, clearSelection, notifySuccess]);

	// Open promote dialog for selected entries
	const handlePromoteSelected = useCallback(async () => {
		const ids = Array.from(selectedIdsRef.current);
		if (ids.length === 0) return;

		// Open the dialog on a valid, selectable project. When the active alias
		// isn't a real project (e.g. the "@personal" fallback with no active
		// project), default to the first available one so promote can't be
		// submitted against a non-existent target.
		const defaultTarget = projects.some((p) => p.alias === projectAlias)
			? projectAlias
			: projects[0]?.alias || projectAlias;

		setPromoteDialog({
			isOpen: true,
			title: "Journal Notes",
			targetProject: defaultTarget,
			keepOriginal: false,
		});
	}, [projectAlias, projects, setPromoteDialog]);

	// Guards against a second click firing another promote while the first is
	// still awaiting, which would create duplicate documents.
	const isPromotingRef = useRef(false);

	// Confirm promote with dialog options
	const handleConfirmPromote = useCallback(async () => {
		if (isPromotingRef.current) return;
		const ids = Array.from(selectedIdsRef.current);
		if (ids.length === 0) return;

		isPromotingRef.current = true;
		try {
			const documentPath = await promoteToDocument({
				entryIds: ids,
				targetProject: promoteDialog.targetProject || projectAlias,
				title: promoteDialog.title || "Journal Notes",
				keepOriginal: promoteDialog.keepOriginal,
			});

			clearSelection();
			setPromoteDialog((prev) => ({ ...prev, isOpen: false }));
			notifySuccess(
				ids.length === 1 ? "Entry promoted to document" : `${ids.length} entries promoted to document`,
			);

			if (onNavigate) {
				onNavigate("document", { documentPath });
			}
		} catch (err) {
			BackendLogger.error("Failed to promote to document:", err);
			notifyError(err instanceof Error ? err.message : "Failed to promote entries");
		} finally {
			isPromotingRef.current = false;
		}
	}, [
		promoteToDocument,
		projectAlias,
		clearSelection,
		onNavigate,
		promoteDialog,
		notifySuccess,
		notifyError,
	]);

	// Escape handler for clearing selection or closing dialog
	useEffect(() => {
		const handleEsc = (e: KeyboardEvent) => {
			if (e.key === "Escape") {
				if (confirmDialog.isOpen) {
					setConfirmDialog((prev) => ({ ...prev, isOpen: false }));
				} else if (selectedIdsRef.current.size > 0 && useDialogStore.getState().openCount === 0) {
					// Modals handle their own Escape; never clear the selection behind them.
					clearSelection();
				}
			}
		};
		window.addEventListener("keydown", handleEsc);
		return () => window.removeEventListener("keydown", handleEsc);
	}, [clearSelection, confirmDialog.isOpen]);

	const goToPrevDay = useCallback(() => {
		setDate(addDaysLocalString(date, -1));
	}, [date, setDate]);

	const goToNextDay = useCallback(() => {
		setDate(addDaysLocalString(date, 1));
	}, [date, setDate]);

	const hotkeys: HotkeyConfig[] = useJournalHotkeysConfig({
		goToPrevDay,
		goToNextDay,
		highlightNext,
		highlightPrevious,
		toggleSelection,
		handleDeleteSelected,
		handlePromoteSelected,
	});

	return {
		// Data
		entries,
		isLoading,
		error,
		isEmpty,
		projectAlias,
		date,
		datesWithEntries,

		// Navigation
		highlightedIndex,
		setHighlightedIndex,
		highlightNext,
		highlightPrevious,

		// Selection
		selectedIds,
		toggleSelection,
		clearSelection,

		// Actions
		setDate,
		handleEntryClick,
		handleDeleteSelected,
		handlePromoteSelected,
		updateEntry,
		addEntry,
		quickCaptureHint,

		// UI
		sidebarSections,
		hotkeys,
		confirmDialog,
		setConfirmDialog,
		promoteDialog,
		setPromoteDialog,
		handleConfirmPromote,
		statusBar: {
			totalEntries: entries.length,
			currentContext: projectAlias,
			selectedCount: selectedIds.size,
		},
	};
}
