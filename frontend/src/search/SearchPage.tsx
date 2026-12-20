import { FolderSearch, SearchX } from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { GranularErrorBoundary, Layout } from "@/app";
import { useMergedConfig } from "@/config/usePreferencesOverrides";
import type * as searchModels from "../../bindings/yanta/internal/search/models";
import { Query } from "../../bindings/yanta/internal/search/service";
import type * as tagModels from "../../bindings/yanta/internal/tag/models";
import { ListActive as ListActiveTags } from "../../bindings/yanta/internal/tag/service";
import { useHelp } from "../help";
import { useProjectContext } from "../project";
import { SEARCH_OPERATORS } from "../search-index/queryParser";
import { useNotification, useSidebarSections } from "../shared/hooks";
import { useLifoEscape } from "../shared/hooks/useLifoEscape";
import type { NavigationState, PageName } from "../shared/types";
import { Button, EmptyState, Input } from "../shared/ui";
import { BackendLogger } from "../shared/utils/backendLogger";
import { SearchResultsSkeleton } from "./SearchResultsSkeleton";

const QUERY_CHIPS = [
	{ label: "tag:idea", insert: "tag:idea" },
	{ label: "project:@work", insert: "project:@work" },
	{ label: 'title:"meeting"', insert: 'title:"meeting"' },
	{ label: '"exact phrase"', insert: '"exact phrase"' },
] as const;

interface SearchResult {
	path: string;
	title: string;
	snippet: string;
	updated: string;
	type: "document" | "note";
	projectAlias: string;
	noteId?: string;
}

export interface GroupedSearchResult {
	path: string;
	title: string;
	snippets: string[];
	updated: string;
	matchCount: number;
	type: "document" | "note";
	projectAlias: string;
	noteId?: string;
}

interface SearchProps {
	onNavigate?: (page: PageName, state?: NavigationState) => void;
	onRegisterToggleSidebar?: (handler: () => void) => void;
}

const SearchComponent: React.FC<SearchProps> = ({ onNavigate, onRegisterToggleSidebar }) => {
	const [rawQuery, setRawQuery] = useState("");
	const [results, setResults] = useState<SearchResult[]>([]);
	const [selectedIndex, setSelectedIndex] = useState(0);
	const [isLoading, setIsLoading] = useState(false);
	const [searchError, setSearchError] = useState<string | null>(null);
	const [queryTime, setQueryTime] = useState<number>(0);

	const { timeouts } = useMergedConfig();
	const { error: notifyError } = useNotification();
	const { currentProject, projects, setCurrentProject } = useProjectContext();
	const { setPageContext } = useHelp();

	const [availableTags, setAvailableTags] = useState<string[]>([]);

	const searchInputRef = useRef<HTMLInputElement | null>(null);
	const searchTimeoutRef = useRef<number | null>(null);
	const searchGenerationRef = useRef(0);
	const [resultsKey, setResultsKey] = useState(0);

	// Set page context for help modal
	useEffect(() => {
		setPageContext([], "Search");
	}, [setPageContext]);

	useEffect(() => {
		searchInputRef.current?.focus();
	}, []);

	useEffect(() => {
		const loadTags = async () => {
			try {
				const tags = await ListActiveTags();
				const tagNames = tags
					.filter((t): t is tagModels.Tag => t !== null)
					.map((t) => t.name)
					.slice(0, 10);
				setAvailableTags(tagNames);
			} catch (err) {
				BackendLogger.error("Failed to load tags:", err);
				notifyError("Failed to load tags");
			}
		};
		loadTags();
	}, []);

	const addFilterToQuery = useCallback((filterType: "project" | "tag", value: string) => {
		const filterSyntax = `${filterType}:${value}`;
		setRawQuery((prev) => {
			const trimmed = prev.trim();
			if (!trimmed) {
				return filterSyntax;
			}
			if (trimmed.includes(filterSyntax)) {
				return prev;
			}
			return `${trimmed} ${filterSyntax}`;
		});
	}, []);

	const handleAddProjectFilter = useCallback(
		(alias: string) => {
			addFilterToQuery("project", alias);
		},
		[addFilterToQuery],
	);

	const handleAddTagFilter = useCallback(
		(tag: string) => {
			addFilterToQuery("tag", tag);
		},
		[addFilterToQuery],
	);

	const handleSeedProjectSearch = useCallback(() => {
		const targetAlias = currentProject?.alias ?? projects[0]?.alias;
		if (!targetAlias) {
			searchInputRef.current?.focus();
			return;
		}
		setRawQuery(`project:${targetAlias}`);
	}, [currentProject?.alias, projects]);

	const performSearch = useCallback(
		async (queryStr: string, requestGeneration: number) => {
			if (!queryStr.trim()) {
				setResults([]);
				setSearchError(null);
				setIsLoading(false);
				return;
			}

			setIsLoading(true);
			setSearchError(null);
			const startTime = performance.now();

			try {
				const searchResults = await Query(queryStr, 50, 0);
				if (requestGeneration !== searchGenerationRef.current) return;

				const endTime = performance.now();
				setQueryTime(Math.round(endTime - startTime));

				if (searchResults && Array.isArray(searchResults)) {
					setResults(
						searchResults
							.filter((r): r is searchModels.Result => r !== null)
							.map((r) => ({
								path: r.id,
								title: r.title,
								snippet: r.snippet,
								updated: r.updated,
								type: (r.type as "document" | "note") || "document",
								projectAlias: r.projectAlias || "",
								noteId: r.noteId,
							})),
					);
					setSelectedIndex(0);
				} else {
					setResults([]);
				}
			} catch (err) {
				if (requestGeneration !== searchGenerationRef.current) return;
				const errorMsg = err instanceof Error ? err.message : "Search failed";
				setSearchError(errorMsg);
				notifyError(`Search error: ${errorMsg}`);
				setResults([]);
			} finally {
				if (requestGeneration === searchGenerationRef.current) setIsLoading(false);
			}
		},
		[notifyError],
	);

	useEffect(() => {
		if (searchTimeoutRef.current) {
			clearTimeout(searchTimeoutRef.current);
		}

		searchGenerationRef.current += 1;
		const generation = searchGenerationRef.current;

		searchTimeoutRef.current = setTimeout(() => {
			performSearch(rawQuery, generation);
		}, timeouts.searchDebounceMs);

		return () => {
			if (searchTimeoutRef.current) {
				clearTimeout(searchTimeoutRef.current);
			}
		};
	}, [rawQuery, performSearch, timeouts.searchDebounceMs]);

	const groupedResults = useMemo(() => {
		const groups = new Map<string, GroupedSearchResult>();

		results.forEach((result) => {
			const existing = groups.get(result.path);
			if (existing) {
				if (!existing.snippets.includes(result.snippet)) {
					existing.snippets.push(result.snippet);
					existing.matchCount += 1;
				}
			} else {
				groups.set(result.path, {
					path: result.path,
					title: result.title,
					snippets: [result.snippet],
					updated: result.updated,
					matchCount: 1,
					type: result.type,
					projectAlias: result.projectAlias,
					noteId: result.noteId,
				});
			}
		});

		return Array.from(groups.values());
	}, [results]);

	useEffect(() => {
		if (selectedIndex > groupedResults.length - 1) {
			setSelectedIndex(Math.max(0, groupedResults.length - 1));
		}
	}, [groupedResults.length, selectedIndex]);

	const openResult = useCallback(
		(index: number) => {
			const result = groupedResults[index];
			if (!result) return;

			// Set the project context
			const projectAlias = result.projectAlias || result.path.split("/")[1];
			const targetProject = projects.find((p) => p.alias === projectAlias);
			if (targetProject) {
				setCurrentProject(targetProject);
			} else {
				BackendLogger.warn(`Project with alias '${projectAlias}' not found in active projects`);
			}

			if (result.type === "note") {
				// Navigate to Journal page with the date and noteId
				// result.updated contains the date (YYYY-MM-DD)
				onNavigate?.("journal", { date: result.updated, noteId: result.noteId });
			} else {
				// Navigate to document page
				onNavigate?.("document", { documentPath: result.path });
			}
		},
		[groupedResults, onNavigate, projects, setCurrentProject],
	);

	useEffect(() => {
		const onKeyDown = (e: KeyboardEvent) => {
			const focused = document.activeElement as HTMLElement | null;
			const isSearchInputFocused = focused === (searchInputRef.current as unknown as HTMLElement);

			if (e.key === "Tab" && isSearchInputFocused && !e.shiftKey) {
				e.preventDefault();
				e.stopPropagation();

				if (groupedResults.length > 0) {
					const firstResult = document.querySelector('[data-result-item="true"]') as HTMLElement;
					if (firstResult) {
						firstResult.focus();
						setSelectedIndex(0);
					}
				} else {
					searchInputRef.current?.blur();
				}
				return;
			}

			if (isSearchInputFocused) return;
			if (focused?.tagName === "INPUT") return;

			if (e.key === "j") {
				e.preventDefault();
				setSelectedIndex((prev) => {
					const newIndex = Math.min(prev + 1, groupedResults.length - 1);
					const resultElement = document.querySelectorAll('[data-result-item="true"]')[
						newIndex
					] as HTMLElement;
					resultElement?.focus();
					return newIndex;
				});
			} else if (e.key === "k") {
				e.preventDefault();
				setSelectedIndex((prev) => {
					const newIndex = Math.max(prev - 1, 0);
					const resultElement = document.querySelectorAll('[data-result-item="true"]')[
						newIndex
					] as HTMLElement;
					resultElement?.focus();
					return newIndex;
				});
			} else if (e.key === "/") {
				e.preventDefault();
				searchInputRef.current?.focus();
				searchInputRef.current?.select();
			} else if (e.key === "Enter" && focused && focused.dataset.resultItem === "true") {
				e.preventDefault();
				openResult(selectedIndex);
			}
		};

		document.addEventListener("keydown", onKeyDown);
		return () => document.removeEventListener("keydown", onKeyDown);
	}, [groupedResults.length, openResult, selectedIndex]);

	useLifoEscape({
		when: true,
		onEscape: () => {
			const focused = document.activeElement as HTMLElement | null;
			const isSearchInputFocused = focused === (searchInputRef.current as unknown as HTMLElement);
			// Only handle Escape when the search input is focused; otherwise decline
			// so Escape isn't swallowed for other consumers.
			if (isSearchInputFocused) {
				searchInputRef.current?.blur();
				if (groupedResults.length > 0) {
					const firstResult = document.querySelector('[data-result-item="true"]') as HTMLElement;
					firstResult?.focus();
				}
				return true;
			}
			return false;
		},
	});

	const sidebarSections = useSidebarSections({
		currentPage: "search",
		onNavigate,
		onOpenDocument: (path) => onNavigate?.("document", { documentPath: path }),
	});

	const renderSnippet = (snippet: string) => {
		// Snippets are meant to contain only <mark> highlight tags. Normalize any
		// <mark …> to a bare <mark> (dropping attributes like onclick), then strip
		// every other tag so document content can't inject arbitrary HTML/scripts.
		const safe = snippet.replace(/<mark\b[^>]*>/gi, "<mark>").replace(/<(?!\/?mark\b)[^>]*>/gi, "");
		// biome-ignore lint/security/noDangerouslySetInnerHtml: sanitized to <mark>-only above
		return <div className="leading-snug text-text" dangerouslySetInnerHTML={{ __html: safe }} />;
	};

	return (
		<Layout
			sidebarSections={sidebarSections}
			currentPage="search"
			headerShortcuts={[
				{ key: "/", label: "focus search" },
				{ key: "Tab", label: "to results" },
				{ key: "j/k", label: "navigate" },
				{ key: "Enter", label: "open" },
				{ key: "Esc", label: "unfocus" },
			]}
			onRegisterToggleSidebar={onRegisterToggleSidebar}
		>
			<div className="flex flex-col h-full">
				{/* Search Header */}
				<div className="p-4 border-b bg-transparent border-glass-border shrink-0">
					<div className="flex items-center gap-3 mb-3">
						<span className="text-base text-accent">/</span>
						<Input
							ref={searchInputRef}
							variant="default"
							placeholder="Search entries..."
							value={rawQuery}
							onChange={(e) => setRawQuery((e.target as HTMLInputElement).value)}
							className="flex-1 text-base bg-surface/80 border-border"
						/>
					</div>

					{/* Filters */}
					<div className="flex items-center gap-3 text-xs flex-wrap">
						{/* Projects */}
						{projects.slice(0, 10).map((p) => (
							<ProjectFilterButton key={p.alias} alias={p.alias} onAddFilter={handleAddProjectFilter} />
						))}

						<span className="px-1 text-text-dim">|</span>

						{/* Tags */}
						{availableTags.map((t) => (
							<TagFilterButton key={t} tag={t} onAddFilter={handleAddTagFilter} />
						))}
					</div>
				</div>

				{/* Search Info Bar */}
				<div className="flex items-center justify-between px-5 py-2 text-xs border-b bg-glass-bg/10 border-glass-border text-text-dim shrink-0">
					<div className="flex gap-4">
						{isLoading && rawQuery.trim() ? (
							<span className="text-yellow">Searching...</span>
						) : rawQuery.trim() ? (
							<>
								<span>
									Found <span className="font-semibold text-text">{groupedResults.length}</span>{" "}
									{groupedResults.length === 1 ? "result" : "results"}
								</span>
								{queryTime > 0 && <span className="text-text-dim">in {queryTime}ms</span>}
							</>
						) : null}
					</div>
					<div className="flex gap-4">
						<span>Syntax:</span>
						{SEARCH_OPERATORS.map((op) => (
							<span key={op} className="font-mono text-accent">
								{op}
							</span>
						))}
					</div>
				</div>

				{/* Results */}
				<div className="p-5 flex-1 overflow-y-auto">
					<GranularErrorBoundary
						key={resultsKey}
						message="Something went wrong in search results."
						onRetry={() => setResultsKey((k) => k + 1)}
					>
						{searchError ? (
							<div className="p-4 text-center bg-surface border border-red/30 rounded text-red">
								Error: {searchError}
							</div>
						) : isLoading && groupedResults.length === 0 ? (
							<SearchResultsSkeleton />
						) : groupedResults.length === 0 ? (
							rawQuery.trim() ? (
								<EmptyState
									icon={<SearchX className="h-6 w-6" aria-hidden="true" />}
									title={`No matches for “${rawQuery.trim()}”`}
									description="Try fewer keywords or clear your filters to widen the search."
									actionLabel="Clear search"
									onAction={() => setRawQuery("")}
									className="min-h-[22rem]"
								/>
							) : (
								<EmptyState
									icon={<FolderSearch className="h-6 w-6" aria-hidden="true" />}
									title="Search your notes"
									description="Start with plain text or try a filter:"
									className="min-h-[22rem]"
								>
									<div className="flex flex-wrap justify-center gap-2 mt-2">
										{QUERY_CHIPS.map((chip) => (
											<button
												key={chip.label}
												type="button"
												onClick={() => {
													setRawQuery((prev) => {
														const trimmed = prev.trim();
														return trimmed ? `${trimmed} ${chip.insert}` : chip.insert;
													});
													searchInputRef.current?.focus();
												}}
												className="px-3 py-1.5 text-xs font-mono rounded-md border border-accent/30 text-accent hover:bg-accent/10 transition-colors"
											>
												{chip.label}
											</button>
										))}
									</div>
								</EmptyState>
							)
						) : (
							<div className="space-y-5" role="listbox" aria-label="Search results">
								{groupedResults.map((r, idx) => (
									<SearchResultCard
										key={r.path}
										result={r}
										index={idx}
										isSelected={idx === selectedIndex}
										onSelect={setSelectedIndex}
										onOpen={openResult}
										renderSnippet={renderSnippet}
									/>
								))}
							</div>
						)}
					</GranularErrorBoundary>
				</div>
			</div>
		</Layout>
	);
};

export const Search = React.memo(SearchComponent);

interface ProjectFilterButtonProps {
	alias: string;
	onAddFilter: (alias: string) => void;
}

const ProjectFilterButton: React.FC<ProjectFilterButtonProps> = React.memo(
	({ alias, onAddFilter }) => {
		const handleClick = useCallback(() => {
			onAddFilter(alias);
		}, [alias, onAddFilter]);

		return (
			<Button
				variant="ghost"
				size="sm"
				className="inline-flex items-center gap-1 border border-purple text-purple hover:bg-purple/10"
				onClick={handleClick}
			>
				{alias}
			</Button>
		);
	},
);

interface TagFilterButtonProps {
	tag: string;
	onAddFilter: (tag: string) => void;
}

const TagFilterButton: React.FC<TagFilterButtonProps> = React.memo(({ tag, onAddFilter }) => {
	const handleClick = useCallback(() => {
		onAddFilter(tag);
	}, [onAddFilter, tag]);

	return (
		<Button
			variant="ghost"
			size="sm"
			className="inline-flex items-center gap-1 border border-green text-green hover:bg-green/10"
			onClick={handleClick}
		>
			#{tag}
		</Button>
	);
});

interface SearchResultCardProps {
	result: GroupedSearchResult;
	index: number;
	isSelected: boolean;
	onSelect: (index: number) => void;
	onOpen: (index: number) => void;
	renderSnippet: (snippet: string) => React.ReactNode;
}

const SearchResultCard: React.FC<SearchResultCardProps> = React.memo(
	({ result, index, isSelected, onSelect, onOpen, renderSnippet }) => {
		const handleClick: React.MouseEventHandler<HTMLDivElement> = () => {
			onSelect(index);
			onOpen(index);
		};

		const handleFocus: React.FocusEventHandler<HTMLDivElement> = () => {
			onSelect(index);
		};

		const handleKeyDown: React.KeyboardEventHandler<HTMLDivElement> = (e) => {
			if (e.key === "Enter" || e.key === " ") {
				e.preventDefault();
				// Stop the native event bubbling to the document-level key handler,
				// which would otherwise open the result a second time.
				e.stopPropagation();
				onSelect(index);
				onOpen(index);
			}
		};

		const isNote = result.type === "note";
		const projectAlias = result.projectAlias || result.path.split("/")[1] || "unknown";

		const cardClasses = `relative p-5 bg-surface/85 border border-border rounded-xl transition-colors cursor-pointer outline-none ${
			isSelected
				? "border-accent ring-1 ring-accent/30 bg-surface"
				: "hover:bg-surface hover:border-glass-border/80"
		}`;

		return (
			<div
				data-result-item="true"
				role="option"
				tabIndex={0}
				aria-selected={isSelected}
				className={cardClasses}
				onClick={handleClick}
				onFocus={handleFocus}
				onKeyDown={handleKeyDown}
			>
				<div className="absolute -left-8 top-4 text-text-dim text-[11px] w-7 text-right">
					{index + 1}
				</div>

				<div className="flex items-center justify-between mb-2">
					<div className="flex items-center gap-3 text-xs">
						<span
							className={`px-2 py-0.5 rounded text-[10px] font-semibold ${
								isNote ? "bg-yellow/20 text-yellow" : "bg-accent/20 text-accent"
							}`}
						>
							{isNote ? "Note" : "Document"}
						</span>
						<span className="text-purple font-semibold">{projectAlias}</span>
						<span className="text-text-dim">{result.updated}</span>
						{result.matchCount > 1 && (
							<span className="px-2 py-0.5 bg-accent/10 text-accent rounded-full text-[10px] font-semibold">
								{result.matchCount} {result.matchCount === 1 ? "match" : "matches"}
							</span>
						)}
					</div>
				</div>

				<div className="mb-3 font-medium text-text-bright">{result.title}</div>

				<div className="space-y-2">
					{result.snippets.map((snippet, snippetIdx) => (
						<div
							// biome-ignore lint/suspicious/noArrayIndexKey: snippets are unique within a result
							key={snippetIdx}
							className="text-sm [&_mark]:bg-yellow/20 [&_mark]:text-yellow [&_mark]:px-1 [&_mark]:rounded [&_mark]:font-semibold pl-3 border-l-2 border-border"
						>
							{renderSnippet(snippet)}
						</div>
					))}
				</div>
			</div>
		);
	},
);
