import { FileText } from "lucide-react";
import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useDocumentContext } from "../../document";
import { usePaneLayout } from "../../pane";
import { useProjectContext } from "../../project";
import { useSearchIndexStore } from "../../search-index/searchIndex.store";
import { useNotification, useRecentDocuments } from "../../shared/hooks";
import { useErrorDialogStore } from "../../shared/stores/errorDialog.store";
import type { NavigationState, PageName } from "../../shared/types";
import type { CommandOption } from "../../shared/ui";
import { formatRelativeTimeFromTimestamp } from "../../shared/utils/date";
import { useCommandPaletteStore } from "../commandPalette.store";
import {
	type CommandRegistryContext,
	registerApplicationCommands,
	registerCreateCommands,
	registerDocumentCommands,
	registerGitCommands,
	registerNavigationCommands,
	registerProjectCommands,
	useCommandRegistryStore,
} from "../registry";
import {
	getRecentlyUsedCommands,
	getTopRecentCommandIds,
	sortCommandsByUsage,
} from "../utils/commandSorting";
import { useCommandUsage } from "./useCommandUsage";

const REGISTRY_SOURCES = [
	"navigation",
	"create",
	"document",
	"git",
	"projects",
	"application",
] as const;

export interface UseGlobalCommandPaletteProps {
	onClose: () => void;
	onNavigate: (page: PageName, state?: NavigationState) => void;
	currentPage?: PageName;
	onToggleArchived?: () => void;
	showArchived?: boolean;
	onToggleSidebar?: () => void;
	onShowHelp?: () => void;
}

export interface UseGlobalCommandPaletteReturn {
	isOpen: boolean;
	handleClose: () => void;
	handleCommandSelect: (command: CommandOption) => void;
	sortedCommands: CommandOption[];
	recentCommands: CommandOption[];
	onSearchChange: (value: string) => void;
}

export function useGlobalCommandPalette(
	props: UseGlobalCommandPaletteProps,
): UseGlobalCommandPaletteReturn {
	const {
		onClose,
		onNavigate,
		currentPage,
		onToggleArchived,
		showArchived,
		onToggleSidebar,
		onShowHelp,
	} = props;

	const isOpen = useCommandPaletteStore((s) => s.isOpen);
	const { projects, currentProject, setCurrentProject, previousProject, switchToLastProject } =
		useProjectContext();
	const { getSelectedDocument } = useDocumentContext();
	const { resetLayout } = usePaneLayout();
	const notification = useNotification();
	const { recentDocuments } = useRecentDocuments();
	const { recordCommandUsage, getAllCommandUsage } = useCommandUsage();
	const onCloseRef = useRef(onClose);
	onCloseRef.current = onClose;
	const onNavigateRef = useRef(onNavigate);
	onNavigateRef.current = onNavigate;
	const getSelectedDocumentRef = useRef(getSelectedDocument);
	getSelectedDocumentRef.current = getSelectedDocument;
	const notificationRef = useRef(notification);
	notificationRef.current = notification;
	const onToggleArchivedRef = useRef(onToggleArchived);
	onToggleArchivedRef.current = onToggleArchived;
	const onToggleSidebarRef = useRef(onToggleSidebar);
	onToggleSidebarRef.current = onToggleSidebar;
	const onShowHelpRef = useRef(onShowHelp);
	onShowHelpRef.current = onShowHelp;
	const resetLayoutRef = useRef(resetLayout);
	resetLayoutRef.current = resetLayout;
	const hasToggleArchived = Boolean(onToggleArchived);
	const hasToggleSidebar = Boolean(onToggleSidebar);
	const hasShowHelp = Boolean(onShowHelp);

	const showGitError = useCallback((error: unknown) => {
		useErrorDialogStore.getState().showError(error);
	}, []);

	const handleClose = useCallback(() => {
		onCloseRef.current();
	}, []);

	const navigate = useCallback((page: PageName, state?: NavigationState) => {
		onNavigateRef.current(page, state);
	}, []);

	const getSelectedDocumentLatest = useCallback(() => {
		return getSelectedDocumentRef.current();
	}, []);

	const onToggleArchivedLatest = useCallback(() => {
		onToggleArchivedRef.current?.();
	}, []);

	const onToggleSidebarLatest = useCallback(() => {
		onToggleSidebarRef.current?.();
	}, []);

	const onShowHelpLatest = useCallback(() => {
		onShowHelpRef.current?.();
	}, []);

	const resetLayoutLatest = useCallback(() => {
		resetLayoutRef.current();
	}, []);

	const handleCommandSelect = useCallback(
		(command: CommandOption) => {
			recordCommandUsage(command.id);
		},
		[recordCommandUsage],
	);

	const [query, setQuery] = useState("");
	useEffect(() => {
		if (!isOpen) setQuery("");
	}, [isOpen]);

	// Quick-switcher: recent documents, plus capped index hits for the current query.
	const searchDocs = useSearchIndexStore((s) => s.search);
	const index = useSearchIndexStore((s) => s.index);
	const documentCommands: CommandOption[] = useMemo(() => {
		if (!isOpen) return [];
		const recentPaths = new Set(recentDocuments.map((doc) => doc.path));
		const commands: CommandOption[] = [];

		// Switch the active project to the document's project before navigating, so
		// opening a doc from another project doesn't leave a mismatched header
		// (mirrors GlobalSearch/SearchPage).
		const switchProjectByAlias = (alias?: string) => {
			const a = (alias || "").replace(/^@+/, "");
			if (!a) return;
			const target = projects.find((p) => p.alias.replace(/^@+/, "") === a);
			if (target) setCurrentProject(target);
		};

		// Add recent documents first
		for (const doc of recentDocuments) {
			commands.push({
				id: `doc-${doc.path}`,
				icon: <FileText className="size-4" />,
				text: doc.title || "Untitled",
				hint: formatRelativeTimeFromTimestamp(doc.lastOpened),
				group: "Documents" as const,
				keywords: [doc.title || "Untitled", doc.path],
				action: () => {
					switchProjectByAlias(doc.projectAlias);
					// The document route reads state.documentPath (not path).
					navigate("document", { documentPath: doc.path });
					handleClose();
				},
			});
		}

		const trimmed = query.trim();
		if (!trimmed || !index) return commands;
		for (const hit of searchDocs(trimmed)) {
			if (hit.type === "note" || recentPaths.has(hit.path)) continue;
			commands.push({
				id: `doc-${hit.path}`,
				icon: <FileText className="size-4" />,
				text: hit.title || "Untitled",
				hint: hit.projectAlias,
				group: "Documents" as const,
				keywords: [hit.title || "Untitled", hit.path],
				forceMount: true,
				action: () => {
					switchProjectByAlias(hit.projectAlias);
					navigate("document", { documentPath: hit.path });
					handleClose();
				},
			});
		}

		return commands;
	}, [
		isOpen,
		query,
		index,
		searchDocs,
		recentDocuments,
		navigate,
		handleClose,
		projects,
		setCurrentProject,
	]);

	// Registry: stable reference so domain registration runs only when context changes
	const registry = useMemo(() => {
		const state = useCommandRegistryStore.getState();
		return {
			setCommands: state.setCommands,
			removeSource: state.removeSource,
			getAllCommands: state.getAllCommands,
		};
	}, []);

	// Build context for domain command registration
	const ctx: CommandRegistryContext = useMemo(
		() => ({
			onNavigate: navigate,
			handleClose,
			currentPage,
			currentProject: currentProject ?? null,
			previousProject: previousProject ?? null,
			projects,
			setCurrentProject,
			switchToLastProject,
			getSelectedDocument: getSelectedDocumentLatest,
			notification: {
				success: (msg: string, options?: { action?: { label: string; onClick: () => void } }) =>
					notificationRef.current.success(msg, options),
				error: (msg: string) => notificationRef.current.error(msg),
				info: (msg: string) => notificationRef.current.info(msg),
				warning: (msg: string) => notificationRef.current.warning(msg),
			},
			showGitError,
			onToggleArchived: hasToggleArchived ? onToggleArchivedLatest : undefined,
			showArchived,
			onToggleSidebar: hasToggleSidebar ? onToggleSidebarLatest : undefined,
			onShowHelp: hasShowHelp ? onShowHelpLatest : undefined,
			resetLayout: resetLayoutLatest,
		}),
		[
			navigate,
			handleClose,
			currentPage,
			currentProject,
			previousProject,
			projects,
			setCurrentProject,
			switchToLastProject,
			getSelectedDocumentLatest,
			showGitError,
			hasToggleArchived,
			onToggleArchivedLatest,
			showArchived,
			hasToggleSidebar,
			onToggleSidebarLatest,
			hasShowHelp,
			onShowHelpLatest,
			resetLayoutLatest,
		],
	);

	// Register all domain commands whenever relevant command composition state changes
	useEffect(() => {
		registerNavigationCommands(registry, ctx);
		registerCreateCommands(registry, ctx);
		registerDocumentCommands(registry, ctx);
		registerGitCommands(registry, ctx);
		registerProjectCommands(registry, ctx);
		registerApplicationCommands(registry, ctx);
	}, [registry, ctx]);

	// Cleanup only on unmount
	useEffect(() => {
		return () => {
			for (const source of REGISTRY_SOURCES) {
				registry.removeSource(source);
			}
		};
	}, [registry]);

	// Subscribe to sources so we only recompute when registry actually changes
	const sources = useCommandRegistryStore((state) => state.sources);
	const commandOptions = useMemo(
		() => useCommandRegistryStore.getState().getAllCommands(),
		[sources],
	);

	// Merge document commands into the sorted command list (always first group)
	const sortedCommands = useMemo(() => {
		const usage = getAllCommandUsage();
		const sorted = sortCommandsByUsage(commandOptions, usage);
		const recentIds = getTopRecentCommandIds(usage, 5);
		const marked = sorted.map((cmd) => ({
			...cmd,
			isRecent: recentIds.has(cmd.id),
		}));
		// Prepend document items for the quick-switcher
		return [...documentCommands, ...marked];
	}, [commandOptions, getAllCommandUsage, documentCommands]);

	const recentCommands = useMemo(() => {
		const usage = getAllCommandUsage();
		return getRecentlyUsedCommands(commandOptions, usage, 5);
	}, [commandOptions, getAllCommandUsage]);

	return {
		isOpen,
		handleClose,
		handleCommandSelect,
		sortedCommands,
		recentCommands,
		onSearchChange: setQuery,
	};
}
