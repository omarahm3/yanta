import { FileText, Search } from "lucide-react";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { useSearchIndexStore } from "../../search-index/searchIndex.store";
import { type RecentDocument, useRecentDocuments } from "../../shared/hooks";
import { cn } from "../../shared/utils/cn";
import { formatRelativeTimeFromTimestamp } from "../../shared/utils/date";
import { usePaneLayout } from "..";

const MAX_SEARCH_RESULTS = 20;

interface DisplayItem {
	path: string;
	title: string;
	projectAlias: string;
	lastOpened: number;
}

export interface EmptyPaneDocumentPickerProps {
	paneId: string;
	isDragOver?: boolean;
	onClose?: () => void;
	onEscapeBack?: () => void;
}

function recentToDisplayItem(doc: RecentDocument): DisplayItem {
	return {
		path: doc.path,
		title: doc.title,
		projectAlias: doc.projectAlias,
		lastOpened: doc.lastOpened,
	};
}

export const EmptyPaneDocumentPicker: React.FC<EmptyPaneDocumentPickerProps> = ({
	paneId,
	isDragOver = false,
	onClose,
	onEscapeBack,
}) => {
	const [query, setQuery] = useState("");
	const [highlightedIndex, setHighlightedIndex] = useState(0);
	const inputRef = useRef<HTMLInputElement>(null);

	const { recentDocuments } = useRecentDocuments();
	const docsById = useSearchIndexStore((s) => s.docsById);
	const { openDocumentInPane, activePaneId } = usePaneLayout();

	const searchResults = useMemo<DisplayItem[]>(() => {
		if (query === "") return [];
		const lowerQuery = query.toLowerCase();
		const results: DisplayItem[] = [];
		for (const doc of docsById.values()) {
			if (doc.type !== "document" || !doc.title.toLowerCase().includes(lowerQuery)) continue;
			results.push({
				path: doc.id,
				title: doc.title,
				projectAlias: doc.projectAlias,
				lastOpened: new Date(doc.updated).getTime(),
			});
			if (results.length === MAX_SEARCH_RESULTS) break;
		}
		return results;
	}, [query, docsById]);

	const displayItems = query === "" ? recentDocuments.map(recentToDisplayItem) : searchResults;

	useEffect(() => {
		if (activePaneId === paneId) {
			inputRef.current?.focus();
		}
	}, [activePaneId, paneId]);

	const openItem = useCallback(
		(item: DisplayItem) => {
			openDocumentInPane(paneId, item.path);
			onClose?.();
		},
		[paneId, openDocumentInPane, onClose],
	);

	const handleKeyDown = useCallback(
		(e: React.KeyboardEvent) => {
			if (e.key === "Escape") {
				e.preventDefault();
				if (onClose) {
					onClose();
					return;
				}
				onEscapeBack?.();
			} else if (e.key === "ArrowDown" || (e.ctrlKey && e.key === "n")) {
				e.preventDefault();
				setHighlightedIndex((prev) => Math.min(prev + 1, displayItems.length - 1));
			} else if (e.key === "ArrowUp" || (e.ctrlKey && e.key === "p")) {
				e.preventDefault();
				setHighlightedIndex((prev) => Math.max(prev - 1, 0));
			} else if (e.key === "Enter") {
				e.preventDefault();
				const item = displayItems[highlightedIndex];
				if (item) {
					openItem(item);
				}
			}
		},
		[displayItems, highlightedIndex, openItem, onClose, onEscapeBack],
	);

	const handleHighlightIndex = useCallback((index: number) => {
		setHighlightedIndex(index);
	}, []);

	if (isDragOver) {
		return (
			<div className="flex flex-1 flex-col items-center justify-center gap-4 text-text-dim select-none transition-colors bg-accent/5">
				<FileText className="w-10 h-10 opacity-40" aria-hidden="true" />
				<p className="text-sm font-medium text-accent">Drop to open here</p>
			</div>
		);
	}

	return (
		<div
			className="flex flex-1 flex-col items-center pt-16 px-4 select-none"
			onKeyDown={handleKeyDown}
		>
			<div className="w-full max-w-sm flex flex-col gap-3">
				<div className="relative">
					<Search
						className="absolute left-2.5 top-1/2 -translate-y-1/2 w-4 h-4 text-text-dim opacity-50"
						aria-hidden="true"
					/>
					<input
						ref={inputRef}
						type="text"
						value={query}
						onChange={(e) => {
							setQuery(e.target.value);
							setHighlightedIndex(0);
						}}
						placeholder="Search documents..."
						className="w-full pl-9 pr-3 py-2 text-sm bg-glass-bg/20 backdrop-blur-sm border border-glass-border rounded-md text-text placeholder:text-text-dim/50 focus:outline-none focus:ring-1 focus:ring-accent"
					/>
				</div>

				<p className="text-xs text-text-dim opacity-60 uppercase tracking-wider px-1">
					{query === "" ? "Recent" : "Results"}
				</p>

				<div className="flex flex-col max-h-80 overflow-y-auto">
					{displayItems.length === 0 ? (
						<p className="text-sm text-text-dim opacity-60 text-center py-4">
							{query === "" ? "No recent documents" : "No matching documents"}
						</p>
					) : (
						displayItems.map((item, index) => (
							<PickerItemRow
								key={item.path}
								item={item}
								index={index}
								isHighlighted={index === highlightedIndex}
								openItem={openItem}
								onHighlight={handleHighlightIndex}
							/>
						))
					)}
				</div>

				<p className="text-xs text-text-dim opacity-40 text-center pt-2">
					↑↓/C-n/C-p navigate · Enter open · Esc {onClose ? "close" : "back"}
				</p>
			</div>
		</div>
	);
};

interface PickerItemRowProps {
	item: DisplayItem;
	index: number;
	isHighlighted: boolean;
	openItem: (item: DisplayItem) => void;
	onHighlight: (index: number) => void;
}

const PickerItemRow: React.FC<PickerItemRowProps> = React.memo(
	({ item, index, isHighlighted, openItem, onHighlight }) => (
		<button
			type="button"
			className={cn(
				"flex items-center gap-2.5 px-2.5 py-2 rounded-md text-left transition-colors cursor-pointer",
				isHighlighted ? "bg-accent/10 text-text" : "text-text-dim hover:bg-glass-bg/20",
			)}
			onClick={() => openItem(item)}
			onMouseEnter={() => onHighlight(index)}
		>
			<FileText className="w-4 h-4 shrink-0 opacity-40" aria-hidden="true" />
			<div className="flex flex-col min-w-0 flex-1">
				<span className="text-sm truncate">{item.title}</span>
				<span className="text-xs opacity-50 truncate">
					{item.projectAlias} · {formatRelativeTimeFromTimestamp(item.lastOpened)}
				</span>
			</div>
		</button>
	),
);
PickerItemRow.displayName = "PickerItemRow";
