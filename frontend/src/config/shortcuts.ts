/**
 * Single source of truth for keyboard shortcuts.
 * Keys use Mantine useHotkey format (mod = Cmd on Mac, Ctrl on Win/Linux).
 * Used by hotkey registration and by Help/Settings display.
 */

import { isMacPlatform } from "@/hotkeys/utils/hotkeyMatcher";

export type ShortcutDef = { key: string; description: string };

/** Global app shortcuts (App.tsx, HelpModal) */
export const GLOBAL_SHORTCUTS = {
	help: { key: "shift+/", description: "Toggle help" },
	quit: { key: "mod+q", description: "Quit (background if enabled)" },
	forceQuit: { key: "mod+shift+q", description: "Force quit application" },
	commandPalette: { key: "mod+K", description: "Open command palette" },
	globalSearch: { key: "mod+shift+F", description: "Search all documents" },
	today: { key: "mod+T", description: "Jump to today's journal" },
	switchProject: { key: "ctrl+Tab", description: "Switch to last project" },
	projectSwitcher: { key: "mod+shift+K", description: "Switch project" },
	navBack: { key: "alt+ArrowLeft", description: "Go back" },
	navForward: { key: "alt+ArrowRight", description: "Go forward" },
	gitSync: { key: "mod+shift+S", description: "Sync to git remote" },
} as const satisfies Record<string, ShortcutDef>;

/** Sidebar (Layout.tsx) */
export const SIDEBAR_SHORTCUTS = {
	toggle: { key: "ctrl+b", description: "Toggle sidebar" },
} as const satisfies Record<string, ShortcutDef>;

/** Vim-style `g` leader sequences (useLeaderKeys). Not user-overridable. */
export const LEADER_SHORTCUTS = {
	dashboard: { key: "g d", description: "Go to Documents" },
	journal: { key: "g j", description: "Go to Journal" },
	search: { key: "g s", description: "Go to Search" },
	projects: { key: "g p", description: "Go to Projects" },
	settings: { key: "g ,", description: "Go to Settings" },
} as const satisfies Record<string, ShortcutDef>;

/** Pane (PaneContent, usePaneHotkeys) */
export const PANE_SHORTCUTS = {
	documentPicker: { key: "alt+O", description: "Toggle document picker overlay" },
	splitRight: { key: "mod+\\", description: "Split pane right" },
	splitDown: { key: "mod+shift+\\", description: "Split pane down" },
	close: { key: "alt+x", description: "Close pane" },
	focusLeft: { key: "alt+h", description: "Focus pane left" },
	focusDown: { key: "alt+j", description: "Focus pane down" },
	focusUp: { key: "alt+k", description: "Focus pane up" },
	focusRight: { key: "alt+l", description: "Focus pane right" },
	focusMode: { key: "alt+z", description: "Toggle focus mode (dim surrounding blocks)" },
} as const satisfies Record<string, ShortcutDef>;

/** Document view (useDocumentController) */
export const DOCUMENT_SHORTCUTS = {
	save: { key: "mod+s", description: "Save document" },
	documentSearch: { key: "mod+F", description: "Find in document" },
	documentReplace: { key: "mod+H", description: "Replace in document" },
	exportMd: { key: "mod+e", description: "Export to Markdown" },
	exportPdf: { key: "mod+shift+e", description: "Export to PDF" },
	back: { key: "Escape", description: "Unfocus editor, or go back to dashboard" },
	unfocus: { key: "mod+shift+C", description: "Unfocus editor" },
	focusEditor: { key: "Enter", description: "Focus editor when unfocused" },
	deleteBlock: { key: "mod+shift+Backspace", description: "Delete block (Document page)" },
	moveBlockUp: { key: "mod+shift+ArrowUp", description: "Move block up" },
	moveBlockDown: { key: "mod+shift+ArrowDown", description: "Move block down" },
	duplicateBlock: { key: "mod+shift+D", description: "Duplicate block" },
	toggleOutline: { key: "mod+shift+O", description: "Toggle document outline" },
} as const satisfies Record<string, ShortcutDef>;

/** Dashboard (useDashboardController) */
export const DASHBOARD_SHORTCUTS = {
	newDocument: { key: "mod+N", description: "Create new document" },
	toggleArchived: { key: "mod+shift+A", description: "Toggle archived documents view" },
	selectAll: { key: "mod+A", description: "Select all documents" },
	permanentDelete: { key: "mod+shift+D", description: "Permanently delete selected documents" },
	toggleSelection: { key: "Space", description: "Select/deselect highlighted document" },
	openHighlighted: { key: "Enter", description: "Open highlighted document" },
	highlightNext: { key: "j", description: "Highlight next document" },
	highlightPrev: { key: "k", description: "Highlight previous document" },
	navigateDown: { key: "ArrowDown", description: "Navigate down" },
	navigateUp: { key: "ArrowUp", description: "Navigate up" },
	move: { key: "mod+M", description: "Move selected documents to another project" },
	archive: { key: "mod+D", description: "Archive selected documents" },
	restore: { key: "mod+U", description: "Restore archived documents" },
	exportMd: { key: "mod+E", description: "Export selected documents to markdown" },
	exportPdf: { key: "mod+shift+E", description: "Export selected documents to PDF" },
	togglePin: { key: "mod+shift+P", description: "Pin/unpin highlighted document in sidebar" },
} as const satisfies Record<string, ShortcutDef>;

/** Journal (useJournalController) */
export const JOURNAL_SHORTCUTS = {
	nextDay: { key: "ctrl+n", description: "Next day" },
	prevDay: { key: "ctrl+p", description: "Previous day" },
	arrowNextDay: { key: "ArrowRight", description: "Next day" },
	arrowPrevDay: { key: "ArrowLeft", description: "Previous day" },
	highlightNext: { key: "j", description: "Highlight next entry" },
	highlightPrev: { key: "k", description: "Highlight previous entry" },
	navigateDown: { key: "ArrowDown", description: "Navigate down" },
	navigateUp: { key: "ArrowUp", description: "Navigate up" },
	toggleSelection: { key: "Space", description: "Select/deselect highlighted entry" },
	delete: { key: "mod+D", description: "Delete selected entries" },
	promote: { key: "mod+shift+p", description: "Promote selected entries to document" },
} as const satisfies Record<string, ShortcutDef>;

/** Projects (Projects.tsx) */
export const PROJECTS_SHORTCUTS = {
	newProject: { key: "mod+N", description: "Create new project" },
	selectNext: { key: "j", description: "Select next project" },
	selectPrev: { key: "k", description: "Select previous project" },
	arrowDown: { key: "ArrowDown", description: "Select next project" },
	arrowUp: { key: "ArrowUp", description: "Select previous project" },
	switchToSelected: { key: "Enter", description: "Switch to selected project" },
	selectAll: { key: "mod+A", description: "Select all projects" },
	archive: { key: "", description: "Archive selected project" },
	restore: { key: "mod+U", description: "Restore archived project" },
	delete: { key: "mod+D", description: "Delete selected project" },
	permanentDelete: { key: "mod+shift+D", description: "Permanently delete selected project" },
	toggleArchivedProjects: {
		key: "ctrl+shift+a",
		description: "Toggle show archived (Projects page)",
	},
} as const satisfies Record<string, ShortcutDef>;

/** Quick capture (QuickCapture.tsx) */
export const QUICK_CAPTURE_SHORTCUTS = {
	save: { key: "ctrl+enter", description: "Save and close" },
	saveAndStay: { key: "shift+enter", description: "Save and stay" },
	cancel: { key: "Escape", description: "Cancel / discard" },
} as const satisfies Record<string, ShortcutDef>;

/** Default quick capture hotkey (user-configurable in settings). Full ShortcutDef for display in Help/Settings. */
export const QUICK_CAPTURE_DEFAULT: ShortcutDef = {
	key: "ctrl+shift+n",
	description: "Open Quick Capture",
};

/** Command line + search UI (page-local shortcuts, not global hotkeys). */
export const COMMAND_LINE_SHORTCUTS = {
	focusCommandLine: { key: ":", description: "Focus command line" },
	exitCommandLine: { key: "Esc", description: "Exit command line" },
} as const satisfies Record<string, ShortcutDef>;

/** Search page (SearchPage.tsx) */
export const SEARCH_SHORTCUTS = {
	focusInput: { key: "/", description: "Focus search input (Search page)" },
	toResults: { key: "Tab", description: "Move to results (Search page)" },
	navigateDown: { key: "j", description: "Navigate down results (Search page)" },
	navigateUp: { key: "k", description: "Navigate up results (Search page)" },
	open: { key: "Enter", description: "Open selected search result" },
	unfocus: { key: "Esc", description: "Unfocus search input (Search page)" },
} as const satisfies Record<string, ShortcutDef>;

/** Settings (useSettingsController default, Settings.tsx nav) */
export const SETTINGS_SHORTCUTS = {
	navNext: { key: "j", description: "Next section" },
	navPrev: { key: "k", description: "Previous section" },
} as const satisfies Record<string, ShortcutDef>;

/** Key part → display string for formatShortcutKeyForDisplay (hoisted to avoid per-call allocation). */
const KEY_DISPLAY_MAP: Record<string, string> = {
	Escape: "ESC",
	" ": "SPACE",
	Enter: "ENTER",
	Tab: "TAB",
	ArrowUp: "↑",
	ArrowDown: "↓",
	ArrowLeft: "←",
	ArrowRight: "→",
};

const MAC_SYMBOL_MAP: Record<string, string> = {
	escape: "⎋",
	enter: "↩",
	tab: "⇥",
	arrowup: "↑",
	arrowdown: "↓",
	arrowleft: "←",
	arrowright: "→",
	" ": "SPACE",
};

const KEY_DISPLAY_MAP_LOWER: Record<string, string> = Object.fromEntries(
	Object.entries(KEY_DISPLAY_MAP).map(([k, v]) => [k.toLowerCase(), v]),
);

/**
 * Format hotkey string for display.
 * Platform-aware: on macOS uses ⌘/⇧/⌥/^ symbols, elsewhere uses Ctrl/Shift/Alt text.
 * "mod" → ⌘ (Mac) / Ctrl (other), "ctrl" → ^ (Mac) / Ctrl (other).
 */
export function formatShortcutKeyForDisplay(key: string): string {
	const isMac = isMacPlatform();
	const parts = key.split("+");

	if (isMac) {
		const mods: string[] = [];
		let mainKey = "KEY";

		for (const part of parts) {
			const normalized = part.trim().toLowerCase();
			if (normalized === "mod" || normalized === "meta" || normalized === "cmd") {
				mods.push("⌘");
			} else if (normalized === "ctrl" || normalized === "control") {
				mods.push("^");
			} else if (normalized === "shift") {
				mods.push("⇧");
			} else if (normalized === "alt" || normalized === "option") {
				mods.push("⌥");
			} else {
				mainKey = MAC_SYMBOL_MAP[normalized] || part.toUpperCase();
			}
		}

		return mods.join("") + mainKey;
	}

	return parts
		.map((part) => {
			const normalized = part.trim().toLowerCase();
			if (normalized === "mod") return "Ctrl";
			if (normalized === "shift") return "Shift";
			if (normalized === "alt") return "Alt";
			if (normalized === "ctrl" || normalized === "control") return "Ctrl";
			if (normalized === "meta" || normalized === "win") return "Win";
			return KEY_DISPLAY_MAP_LOWER[normalized] || part.toUpperCase();
		})
		.join("+");
}

/** Display key → config key (HotkeyInput outputs raw key names; normalize edge cases). */
const DISPLAY_TO_KEY_MAP: Record<string, string> = {
	ESC: "Escape",
	SPACE: " ",
	Space: " ",
	ENTER: "Enter",
	TAB: "Tab",
	"↑": "ArrowUp",
	"↓": "ArrowDown",
	"←": "ArrowLeft",
	"→": "ArrowRight",
};

/**
 * Convert HotkeyInput display format to config format (e.g. "Ctrl+K" → "mod+K").
 * platform: "windows" | "darwin" | "linux" — mod = Ctrl on Win/Linux, Cmd on Mac.
 */
export function parseDisplayKeyToConfigKey(displayKey: string, platform: string): string {
	const isMac = platform === "darwin";
	return displayKey
		.split("+")
		.map((part) => {
			const normalized = part.trim();
			if (normalized === "Ctrl") return isMac ? "ctrl" : "mod";
			if (normalized === "Win" || normalized === "Meta") return isMac ? "mod" : "meta";
			if (normalized === "Shift") return "shift";
			if (normalized === "Alt") return "alt";
			return DISPLAY_TO_KEY_MAP[normalized] ?? normalized;
		})
		.join("+");
}

/**
 * Hidden from Settings because no consumer reads them, the browser handles them
 * natively (search Tab/Enter/Esc), or the binding matches e.code (pane.focusMode:
 * Alt+Z yields "Ω" on macOS, so event.key matching cannot honor a rebind).
 */
const NON_REBINDABLE = new Set([
	"commandLine.focusCommandLine",
	"commandLine.exitCommandLine",
	"projects.selectAll",
	"projects.toggleArchivedProjects",
	"search.toResults",
	"search.open",
	"search.unfocus",
	"pane.focusMode",
]);

/** Flatten all config shortcuts for Settings table. IDs use config key names (e.g. global.help) for stable, safe identifiers. */
export function getShortcutsForSettings(): { id: string; action: string; key: string }[] {
	const entries: { id: string; action: string; key: string }[] = [];

	const pushAll = (group: string, defs: Record<string, ShortcutDef>) => {
		for (const [name, def] of Object.entries(defs)) {
			const id = `${group}.${name}`;
			if (NON_REBINDABLE.has(id)) continue;
			entries.push({ id, action: def.description, key: def.key });
		}
	};

	pushAll("global", GLOBAL_SHORTCUTS);
	pushAll("sidebar", SIDEBAR_SHORTCUTS);
	pushAll("document", DOCUMENT_SHORTCUTS);
	pushAll("dashboard", DASHBOARD_SHORTCUTS);
	pushAll("journal", JOURNAL_SHORTCUTS);
	pushAll("projects", PROJECTS_SHORTCUTS);
	entries.push({
		id: "quickCapture.default",
		action: QUICK_CAPTURE_DEFAULT.description,
		key: QUICK_CAPTURE_DEFAULT.key,
	});
	pushAll("quickCapture", QUICK_CAPTURE_SHORTCUTS);
	pushAll("settings", SETTINGS_SHORTCUTS);
	pushAll("commandLine", COMMAND_LINE_SHORTCUTS);
	pushAll("search", SEARCH_SHORTCUTS);
	pushAll("pane", PANE_SHORTCUTS);

	return entries;
}

/** Build settings shortcuts from merged config (for user-overridable shortcuts). */
export function getShortcutsForSettingsFromMerged(shortcuts: {
	global: Record<string, ShortcutDef>;
	sidebar: Record<string, ShortcutDef>;
	document: Record<string, ShortcutDef>;
	dashboard: Record<string, ShortcutDef>;
	journal: Record<string, ShortcutDef>;
	projects: Record<string, ShortcutDef>;
	quickCapture: Record<string, ShortcutDef> & { default: ShortcutDef };
	settings: Record<string, ShortcutDef>;
	commandLine: Record<string, ShortcutDef>;
	search: Record<string, ShortcutDef>;
	pane: Record<string, ShortcutDef>;
}): { id: string; action: string; key: string }[] {
	const entries: { id: string; action: string; key: string }[] = [];
	const pushAll = (group: string, defs: Record<string, ShortcutDef>) => {
		for (const [name, def] of Object.entries(defs)) {
			const id = `${group}.${name}`;
			if (NON_REBINDABLE.has(id)) continue;
			entries.push({ id, action: def.description, key: def.key });
		}
	};
	pushAll("global", shortcuts.global);
	pushAll("sidebar", shortcuts.sidebar);
	pushAll("document", shortcuts.document);
	pushAll("dashboard", shortcuts.dashboard);
	pushAll("journal", shortcuts.journal);
	pushAll("projects", shortcuts.projects);
	entries.push({
		id: "quickCapture.default",
		action: shortcuts.quickCapture.default.description,
		key: shortcuts.quickCapture.default.key,
	});
	const { default: _, ...rest } = shortcuts.quickCapture;
	pushAll("quickCapture", rest);
	pushAll("settings", shortcuts.settings);
	pushAll("commandLine", shortcuts.commandLine);
	pushAll("search", shortcuts.search);
	pushAll("pane", shortcuts.pane);
	return entries;
}

/** Help modal section items derived from config (key formatted for display). Editor left empty so it is filled only by runtime-registered hotkeys (avoids duplication). */
export function getHelpShortcutsFromConfig(): {
	global: { key: string; description: string }[];
	documents: { key: string; description: string }[];
	journal: { key: string; description: string }[];
	editor: { key: string; description: string }[];
} {
	const fmt = (d: ShortcutDef) => ({
		key: formatShortcutKeyForDisplay(d.key),
		description: d.description,
	});
	return {
		global: [
			...Object.values(GLOBAL_SHORTCUTS).map(fmt),
			...Object.values(SIDEBAR_SHORTCUTS).map(fmt),
		],
		documents: [fmt(DASHBOARD_SHORTCUTS.newDocument), fmt(DOCUMENT_SHORTCUTS.save)],
		journal: [fmt(JOURNAL_SHORTCUTS.prevDay), fmt(JOURNAL_SHORTCUTS.nextDay)],
		editor: [],
	};
}

/** Help modal items from merged shortcuts (for user-overridable shortcuts). */
export function getHelpShortcutsFromMerged(shortcuts: {
	global: Record<string, ShortcutDef>;
	sidebar: Record<string, ShortcutDef>;
	dashboard: Record<string, ShortcutDef>;
	document: Record<string, ShortcutDef>;
	journal: Record<string, ShortcutDef>;
}): {
	global: { key: string; description: string }[];
	documents: { key: string; description: string }[];
	journal: { key: string; description: string }[];
	editor: { key: string; description: string }[];
} {
	const fmt = (d: ShortcutDef) => ({
		key: formatShortcutKeyForDisplay(d.key),
		description: d.description,
	});
	return {
		global: [
			...Object.values(shortcuts.global).map(fmt),
			...Object.values(shortcuts.sidebar).map(fmt),
		],
		documents: [fmt(shortcuts.dashboard.newDocument), fmt(shortcuts.document.save)],
		journal: [fmt(shortcuts.journal.prevDay), fmt(shortcuts.journal.nextDay)],
		editor: [],
	};
}

/** All shortcut keys flattened for conflict checks (e.g. shortcut-conflicts.test). */
export const ALL_SHORTCUT_KEYS = [
	...Object.values(GLOBAL_SHORTCUTS).map((s) => s.key),
	...Object.values(SIDEBAR_SHORTCUTS).map((s) => s.key),
	...Object.values(PANE_SHORTCUTS).map((s) => s.key),
	...Object.values(DOCUMENT_SHORTCUTS).map((s) => s.key),
	...Object.values(DASHBOARD_SHORTCUTS).map((s) => s.key),
	...Object.values(JOURNAL_SHORTCUTS).map((s) => s.key),
	...Object.values(PROJECTS_SHORTCUTS).map((s) => s.key),
	...Object.values(QUICK_CAPTURE_SHORTCUTS).map((s) => s.key),
	QUICK_CAPTURE_DEFAULT.key,
	...Object.values(SETTINGS_SHORTCUTS).map((s) => s.key),
] as const;
