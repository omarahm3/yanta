import type React from "react";
import { useEffect, useRef } from "react";
import { cn } from "../utils/cn";

export interface TableColumn {
	key: string;
	label: string;
	width?: string;
	align?: "left" | "center" | "right";
	sortable?: boolean;
	sortDirection?: "asc" | "desc" | null;
	onSort?: () => void;
}

export interface TableRow {
	id: string;
	[key: string]: React.ReactNode;
}

export interface TableProps {
	columns: TableColumn[];
	rows: TableRow[];
	selectedRowId?: string;
	onRowSelect?: (row: TableRow) => void;
	onRowDoubleClick?: (row: TableRow) => void;
	className?: string;
}

export const Table: React.FC<TableProps> = ({
	columns,
	rows,
	selectedRowId,
	onRowSelect,
	onRowDoubleClick,
	className,
}) => {
	const containerRef = useRef<HTMLDivElement>(null);

	useEffect(() => {
		if (!selectedRowId) return;
		const row = containerRef.current?.querySelector<HTMLElement>(`[data-row-id="${selectedRowId}"]`);
		if (!row) return;
		if (document.activeElement?.matches('[role="grid"] [data-row-id]')) {
			row.focus({ preventScroll: true });
		}
		row.scrollIntoView({ block: "nearest" });
	}, [selectedRowId]);

	const getColumnStyles = (column: TableColumn) => {
		const baseStyles = "px-3 py-2";
		const alignStyles = {
			left: "text-left",
			center: "text-center",
			right: "text-right",
		};
		return cn(baseStyles, alignStyles[column.align || "left"]);
	};

	const gridTemplateColumns = columns
		.map((col) => {
			const w = col.width ?? "1fr";
			if (w === "auto") return "minmax(5rem, 1fr)";
			if (w.endsWith("px")) {
				const n = Number.parseFloat(w);
				return Number.isFinite(n) && n <= 48 ? w : `minmax(0, ${w})`;
			}
			return w;
		})
		.join(" ");

	return (
		<div ref={containerRef} role="grid" className={cn("w-full min-w-0 overflow-x-auto", className)}>
			<div
				role="row"
				tabIndex={-1}
				className="grid mb-2 border-b border-glass-border"
				style={{ gridTemplateColumns }}
			>
				{columns.map((column) => (
					<div
						key={column.key}
						role="columnheader"
						tabIndex={column.sortable ? 0 : -1}
						className={cn(
							"min-w-0 overflow-hidden px-3 py-2 text-text-dim text-xs uppercase tracking-wider font-medium",
							getColumnStyles(column),
							column.sortable && "cursor-pointer select-none hover:text-text transition-colors",
						)}
						onClick={column.sortable ? column.onSort : undefined}
						onKeyDown={
							column.sortable
								? (e) => {
										if (e.key === "Enter" || e.key === " ") {
											e.preventDefault();
											column.onSort?.();
										}
									}
								: undefined
						}
						aria-sort={
							column.sortDirection === "asc"
								? "ascending"
								: column.sortDirection === "desc"
									? "descending"
									: undefined
						}
					>
						<span className="inline-flex items-center gap-1">
							{column.label}
							{column.sortDirection === "asc" && "\u2191"}
							{column.sortDirection === "desc" && "\u2193"}
						</span>
					</div>
				))}
			</div>

			<div className="space-y-0.5">
				{rows.map((row, index) => (
					<div
						key={row.id}
						role="row"
						data-row-id={row.id}
						className={cn(
							"grid rounded cursor-pointer transition-all duration-200 items-start",
							"hover:bg-glass-bg/20 focus:outline-none focus:ring-2 focus:ring-accent",
							selectedRowId === row.id && "bg-glass-bg/30 border-l-2 border-accent",
						)}
						style={{ gridTemplateColumns }}
						onClick={() => onRowSelect?.(row)}
						onDoubleClick={() => onRowDoubleClick?.(row)}
						onKeyDown={(e) => {
							if (e.target !== e.currentTarget) return;
							if (e.key === "Enter" || e.key === " ") {
								e.preventDefault();
								onRowSelect?.(row);
							}
						}}
						tabIndex={selectedRowId === row.id || (!selectedRowId && index === 0) ? 0 : -1}
						aria-selected={selectedRowId === row.id || undefined}
					>
						{columns.map((column) => (
							<div
								key={column.key}
								role="gridcell"
								tabIndex={-1}
								className={cn(
									"min-w-0 min-h-[2rem] flex items-center overflow-hidden px-3 py-2.5 text-sm",
									getColumnStyles(column),
								)}
							>
								<div className="min-w-0 overflow-hidden w-full">{row[column.key]}</div>
							</div>
						))}
					</div>
				))}
			</div>
		</div>
	);
};
