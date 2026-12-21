import type { Project } from "../../shared/types";
import type { Document } from "../../shared/types/Document";
import type { NavigationState, PageName } from "../../shared/types/navigation";
import type { CommandOption } from "../../shared/ui";
import type { ToastOptions } from "../../shared/ui/Toast";

/**
 * Context passed to domain command registration functions.
 * Provides navigation, project/document state, and callbacks needed to build commands.
 * Uses app Project type so GlobalCommandPalette can satisfy this without type casts.
 */
export interface CommandRegistryContext {
	onNavigate: (page: PageName, state?: NavigationState) => void;
	handleClose: () => void;
	currentPage?: PageName;
	currentProject: Project | null;
	previousProject: Project | null;
	projects: Project[];
	setCurrentProject: (project: Project | undefined) => void;
	switchToLastProject: () => void;
	getSelectedDocument: () => Pick<Document, "path" | "kind" | "title" | "projectAlias"> | null;
	notification: {
		success: (msg: string, options?: ToastOptions) => void;
		error: (msg: string) => void;
		info: (msg: string) => void;
		warning: (msg: string) => void;
	};
	showGitError: (error: unknown) => void;
	onToggleArchived?: () => void;
	showArchived?: boolean;
	onToggleSidebar?: () => void;
	onShowHelp?: () => void;
	resetLayout: () => void;
}

/** Registry interface: register commands per source and retrieve flattened list. */
export interface CommandRegistry {
	setCommands: (source: string, commands: CommandOption[]) => void;
	removeSource: (source: string) => void;
	getAllCommands: () => CommandOption[];
}

export type { CommandOption };
