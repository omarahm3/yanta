import { Menu, X } from "lucide-react";
import type React from "react";
import { type ReactNode, useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useMergedConfig } from "@/config/usePreferencesOverrides";
import {
	selectCanGoBack,
	selectCanGoForward,
	useNavHistoryStore,
} from "@/shared/stores/navHistory.store";
import { type SyncOutcome, useSyncStore } from "@/shared/stores/sync.store";
import { SyncStatus } from "../../bindings/yanta/internal/git/models";
import { useHotkeys } from "../hotkeys";
import { useProjectContext } from "../project";
import {
	getGlobalFooterHints,
	useFooterHints,
	useFooterHintsSetting,
	useGitStatus,
	useSidebarSetting,
} from "../shared/hooks";
import { useResponsive } from "../shared/hooks/useResponsive";
import type { PageName } from "../shared/types";
import {
	type BreadcrumbItem,
	FooterHintBar,
	GitStatusIndicator,
	HeaderBar,
	type SidebarSection,
	Sidebar as UISidebar,
} from "../shared/ui";
import { cn } from "../shared/utils/cn";
import { useTitleBarContext } from "./context";
import { useProjectSwitchNotification } from "./hooks/useProjectSwitchNotification";

function getSyncFailureLabel(status: SyncOutcome | null): string | null {
	switch (status) {
		case SyncStatus.SyncStatusConflict:
			return "Sync conflict";
		case SyncStatus.SyncStatusPushFailed:
		case SyncStatus.SyncStatusError:
			return "Sync failed";
		default:
			return null;
	}
}

function formatLastSync(timestamp: number): string {
	if (!timestamp || !Number.isFinite(timestamp)) return "never";
	const diffMs = Date.now() - timestamp;
	const diffSec = Math.floor(diffMs / 1000);
	if (diffSec < 60) return "just now";
	const diffMin = Math.floor(diffSec / 60);
	if (diffMin < 60) return `${diffMin}m ago`;
	const diffHr = Math.floor(diffMin / 60);
	if (diffHr < 24) return `${diffHr}h ago`;
	const diffDays = Math.floor(diffHr / 24);
	return `${diffDays}d ago`;
}

const getPageDisplayName = (page: PageName): string => {
	switch (page) {
		case "dashboard":
			return "Documents";
		case "document":
			return "Document";
		case "journal":
			return "Journal";
		case "settings":
			return "Settings";
		case "projects":
			return "Projects";
		case "search":
			return "Search";
		default:
			return page.charAt(0).toUpperCase() + page.slice(1);
	}
};

export interface LayoutProps {
	sidebarTitle?: string;
	sidebarSections?: SidebarSection[];
	sidebarContent?: ReactNode;
	breadcrumb?: string;
	breadcrumbs?: BreadcrumbItem[];
	currentPage: PageName;
	headerShortcuts?: Array<{
		key: string;
		label: string;
	}>;
	headerActions?: ReactNode;
	children: ReactNode;
	onRegisterToggleSidebar?: (handler: () => void) => void;
	hasSelection?: boolean;
	selectionArchived?: boolean;
	documentCount?: number;
}

const dedupeFooterHints = (
	hints: Array<{
		key: string;
		label: string;
		priority?: 1 | 2 | 3;
	}>,
) => {
	const seen = new Set<string>();
	return hints.filter((hint) => {
		const duplicateKey = `${hint.key}-${hint.label}`;
		if (seen.has(duplicateKey)) return false;
		seen.add(duplicateKey);
		return true;
	});
};

const getDataMode = (page: PageName): "documents" | "journal" | "neutral" => {
	switch (page) {
		case "dashboard":
		case "document":
			return "documents";
		case "journal":
			return "journal";
		default:
			return "neutral";
	}
};

export const Layout: React.FC<LayoutProps> = ({
	sidebarTitle: _sidebarTitle,
	sidebarSections,
	sidebarContent,
	breadcrumb,
	breadcrumbs,
	currentPage,
	headerShortcuts = [],
	headerActions,
	children,
	onRegisterToggleSidebar,
	hasSelection,
	selectionArchived,
	documentCount,
}) => {
	const { sidebarVisible, toggleSidebar, isLoading: sidebarLoading } = useSidebarSetting();
	const { showFooterHints, isLoading: footerHintsLoading } = useFooterHintsSetting();
	const { currentProject } = useProjectContext();
	useProjectSwitchNotification();
	const { heightInRem } = useTitleBarContext();
	const { hints: footerHints } = useFooterHints({
		currentPage,
		hasSelection,
		selectionArchived,
		documentCount,
	});
	const { isBelowLg } = useResponsive();
	const [manualSidebarOpen, setManualSidebarOpen] = useState(false);
	const canGoBack = useNavHistoryStore(selectCanGoBack);
	const canGoForward = useNavHistoryStore(selectCanGoForward);
	const { status: gitStatus, isLoading: gitStatusLoading } = useGitStatus(30_000);
	const syncInProgress = useSyncStore((s) => s.inProgress);
	const lastSynced = useSyncStore((s) => s.lastSynced);
	const syncStatus = useSyncStore((s) => s.status);
	const syncError = useSyncStore((s) => s.lastError);
	const syncFailureLabel = getSyncFailureLabel(syncStatus);
	const goBack = useCallback(() => {
		if (typeof window !== "undefined" && useNavHistoryStore.getState().index > 0) {
			window.history.back();
		}
	}, []);
	const goForward = useCallback(() => {
		if (typeof window === "undefined") return;
		const { index, maxIndex } = useNavHistoryStore.getState();
		if (index < maxIndex) window.history.forward();
	}, []);

	const allFooterHints = useMemo(
		() => dedupeFooterHints([...getGlobalFooterHints(), ...footerHints]),
		[footerHints],
	);

	useEffect(() => {
		if (onRegisterToggleSidebar) {
			onRegisterToggleSidebar(() => {
				toggleSidebar();
			});
		}
	}, [onRegisterToggleSidebar, toggleSidebar]);

	const { shortcuts } = useMergedConfig();
	const sidebar = shortcuts.sidebar;

	const sidebarToggleHotkeys = useMemo(
		() => [
			{
				...sidebar.toggle,
				handler: () => {
					toggleSidebar();
				},
				allowInInput: false,
				category: "navigation",
			},
		],
		[toggleSidebar, sidebar],
	);

	useHotkeys(sidebarToggleHotkeys);

	const dataMode = getDataMode(currentPage);

	const contentRef = useRef<HTMLDivElement>(null);
	const currentProjectId = currentProject?.id;
	useEffect(() => {
		const el = contentRef.current;
		if (!el) return;
		el.classList.remove("animate-fade-in");
		void el.offsetWidth;
		el.classList.add("animate-fade-in");
	}, [currentProjectId]);

	const layoutStyle = useMemo(() => ({ height: `calc(100vh - ${heightInRem}rem)` }), [heightInRem]);

	// The sidebar (icon rail + sections panel) is shown when the persisted toggle
	// is on and the viewport is wide enough; it is force-collapsed on narrow
	// viewports where the content needs the full width. While the setting is still
	// loading we keep it shown to avoid a collapse flash on first paint.
	// On narrow viewports, the user can manually open the sidebar via the
	// hamburger button in the header; it overlays the content.
	const effectiveSidebarVisible = manualSidebarOpen || (sidebarVisible && !isBelowLg);
	const sidebarShown = sidebarLoading || effectiveSidebarVisible;

	useEffect(() => {
		if (!isBelowLg && manualSidebarOpen) {
			setManualSidebarOpen(false);
		}
	}, [isBelowLg, manualSidebarOpen]);

	return (
		<div
			data-testid="layout-root"
			data-sidebar-visible={sidebarShown ? "true" : "false"}
			data-mode={dataMode}
			className="layout-root relative flex overflow-hidden font-sans text-sm leading-relaxed bg-bg-dark text-text selection:bg-accent/30 selection:text-text-bright"
			style={layoutStyle}
		>
			<button
				type="button"
				onClick={() => contentRef.current?.focus()}
				className="sr-only focus:not-sr-only focus:absolute focus:top-2 focus:left-2 focus:z-40 focus:px-3 focus:py-2 focus:rounded-md focus:bg-accent focus:text-bg"
			>
				Skip to main content
			</button>
			<div
				inert={!sidebarShown}
				className={cn(
					"sidebar-transition relative z-20 h-full",
					sidebarShown ? "sidebar-visible" : "sidebar-hidden",
				)}
			>
				{sidebarContent ? (
					sidebarContent
				) : (
					<UISidebar sections={sidebarSections || []} className="bg-surface border-r border-border" />
				)}
			</div>

			<div
				role="main"
				className="flex flex-col flex-1 overflow-hidden main-content-transition relative z-10 bg-bg"
			>
				{currentPage !== "settings" && (
					<div className="sticky top-0 z-40">
						<HeaderBar
							breadcrumbs={breadcrumbs}
							breadcrumb={breadcrumb || currentProject?.name || "No Project"}
							currentPage={getPageDisplayName(currentPage)}
							projectAlias={currentProject?.alias}
							shortcuts={headerShortcuts}
							headerActions={
								<div className="flex items-center gap-2">
									{isBelowLg && (
										<button
											type="button"
											onClick={() => setManualSidebarOpen((v) => !v)}
											aria-label={manualSidebarOpen ? "Close navigation" : "Open navigation"}
											title={manualSidebarOpen ? "Close navigation" : "Open navigation"}
											className="flex h-7 w-7 items-center justify-center rounded-md text-text-dim transition-colors hover:bg-accent/8 hover:text-text focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-accent"
										>
											{manualSidebarOpen ? (
												<X className="h-4 w-4" aria-hidden="true" />
											) : (
												<Menu className="h-4 w-4" aria-hidden="true" />
											)}
										</button>
									)}
									{headerActions}
								</div>
							}
							onBack={goBack}
							onForward={goForward}
							canGoBack={canGoBack}
							canGoForward={canGoForward}
						/>
					</div>
				)}

				<div className="flex-1 overflow-hidden relative">
					<div
						ref={contentRef}
						id="main-content"
						tabIndex={-1}
						className="h-full w-full overflow-y-auto overflow-x-hidden p-0 animate-fade-in scroll-smooth focus:outline-none"
					>
						{children}
					</div>
				</div>

				{((!footerHintsLoading && showFooterHints) || gitStatus?.enabled) && (
					<div className="flex items-center justify-between min-h-8 bg-surface border-t border-border z-40">
						{!footerHintsLoading && showFooterHints && (
							<FooterHintBar hints={allFooterHints} className="flex-1 min-w-0 border-t-0 bg-transparent" />
						)}
						{gitStatus?.enabled && (
							<div className="flex items-center gap-2 px-3 shrink-0">
								{lastSynced && (
									<span className="text-xs text-text-dim">Last synced {formatLastSync(lastSynced.at)}</span>
								)}
								{syncFailureLabel && (
									<span className="text-xs text-red" title={syncError ?? undefined}>
										{syncFailureLabel}
									</span>
								)}
								<GitStatusIndicator
									status={gitStatus}
									isLoading={gitStatusLoading || syncInProgress}
									compact
								/>
							</div>
						)}
					</div>
				)}
			</div>
		</div>
	);
};
