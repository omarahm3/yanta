import { ArrowLeft } from "lucide-react";
import React, { useCallback, useMemo } from "react";
import { getCommandIdForKeyboardEvent } from "../utils/shortcuts";
import {
	CommandDialog,
	CommandEmpty,
	CommandGroup,
	CommandInput,
	CommandItem,
	CommandList,
} from "./command";
import { Kbd } from "./Kbd";

export interface CommandOption {
	id: string;
	icon: React.ReactNode;
	text: string;
	hint?: string;
	shortcut?: string;
	group?: string;
	keywords?: string[];
	action: () => void;
	/** When true, keeps the palette open after selecting (e.g. for sub-palette transitions) */
	keepOpen?: boolean;
	/** When true, displays a subtle "Recent" indicator for this command */
	isRecent?: boolean;
	/** When true, cmdk always renders the item; used for search hits it would otherwise filter out */
	forceMount?: boolean;
}

export interface SubPaletteItem {
	id: string;
	icon?: React.ReactNode;
	text: string;
	hint?: string;
	action: () => void;
}

// Define the canonical group order — Documents first for quick-switcher
const GROUP_ORDER = [
	"Documents",
	"Navigation",
	"Create",
	"Document",
	"Git",
	"Projects",
	"Application",
] as const;

// Helper to sort commands by group
function groupCommands(commands: CommandOption[]): Map<string, CommandOption[]> {
	const grouped = new Map<string, CommandOption[]>();

	for (const groupName of GROUP_ORDER) {
		grouped.set(groupName, []);
	}
	grouped.set("Other", []);

	for (const command of commands) {
		const group = command.group || "Other";
		const groupCommands = grouped.get(group);
		if (groupCommands) {
			groupCommands.push(command);
		} else {
			grouped.get("Other")?.push(command);
		}
	}

	for (const [groupName, cmds] of grouped) {
		if (cmds.length === 0) {
			grouped.delete(groupName);
		}
	}

	return grouped;
}

interface CommandPaletteItemProps {
	command: CommandOption;
	onSelect: (command: CommandOption) => void;
}

const CommandPaletteItem: React.FC<CommandPaletteItemProps> = React.memo(
	({ command, onSelect }) => {
		const handleSelect = useCallback(() => {
			onSelect(command);
		}, [command, onSelect]);

		return (
			<CommandItem
				value={[command.text, ...(command.keywords || []), command.shortcut].filter(Boolean).join(" ")}
				keywords={command.hint ? [command.hint] : undefined}
				forceMount={Boolean(command.forceMount)}
				onSelect={handleSelect}
			>
				{command.icon ? (
					<span className="w-4 shrink-0 text-text-dim">{command.icon}</span>
				) : (
					<span className="w-4 shrink-0" />
				)}
				<span className="flex-1 truncate">{command.text}</span>
				{command.isRecent && (
					<span
						className="ml-auto inline-flex h-1.5 w-1.5 rounded-full bg-accent/60"
						aria-label="Recently used"
						data-testid="recent-indicator"
					/>
				)}
				{command.shortcut ? (
					<Kbd className="ml-2 tracking-wider">{command.shortcut}</Kbd>
				) : command.hint ? (
					<span data-slot="command-shortcut" className="ml-2 shrink-0 text-xs text-text-dim">
						{command.hint}
					</span>
				) : null}
			</CommandItem>
		);
	},
);
CommandPaletteItem.displayName = "CommandPaletteItem";

interface SubPaletteItemRowProps {
	item: SubPaletteItem;
	onSelect: (item: SubPaletteItem) => void;
}

const SubPaletteItemRow: React.FC<SubPaletteItemRowProps> = React.memo(({ item, onSelect }) => {
	const handleSelect = useCallback(() => {
		onSelect(item);
	}, [item, onSelect]);

	return (
		<CommandItem value={item.text} onSelect={handleSelect}>
			{item.icon ? (
				<span className="w-4 shrink-0 text-text-dim">{item.icon}</span>
			) : (
				<span className="w-4 shrink-0" />
			)}
			<span className="flex-1 truncate">{item.text}</span>
			{item.hint && <span className="ml-2 shrink-0 text-xs text-text-dim">{item.hint}</span>}
		</CommandItem>
	);
});
SubPaletteItemRow.displayName = "SubPaletteItemRow";

export interface CommandPaletteProps {
	isOpen: boolean;
	onClose: () => void;
	onCommandSelect: (command: CommandOption) => void;
	commands: CommandOption[];
	placeholder?: string;
	subPaletteItems?: SubPaletteItem[];
	subPaletteTitle?: string;
	onSubPaletteBack?: () => void;
	/** Commands to show in a "Recently used" section on empty query. */
	recentCommands?: CommandOption[];
	onSearchChange?: (value: string) => void;
}

const FOOTER_HINTS = [
	{ key: "↑↓", label: "Navigate" },
	{ key: "↵", label: "Select" },
];

export const CommandPalette: React.FC<CommandPaletteProps> = ({
	isOpen,
	onClose,
	onCommandSelect,
	commands,
	placeholder = "Type a command or search documents...",
	subPaletteItems,
	subPaletteTitle,
	onSubPaletteBack,
	recentCommands,
	onSearchChange,
}) => {
	const isSubPaletteMode = !!subPaletteItems;
	const [search, setSearch] = React.useState("");
	// Clear the query on close so reopening starts fresh and shows "Recently used".
	React.useEffect(() => {
		if (!isOpen) {
			setSearch("");
		}
	}, [isOpen]);
	const showRecent =
		!isSubPaletteMode && search === "" && recentCommands && recentCommands.length > 0;

	const handleSelect = useCallback(
		(command: CommandOption) => {
			command.action();
			onCommandSelect(command);
			if (!command.keepOpen) {
				onClose();
			}
		},
		[onCommandSelect, onClose],
	);

	const handleSubPaletteSelect = useCallback(
		(item: SubPaletteItem) => {
			item.action();
			onClose();
		},
		[onClose],
	);

	const handleOpenChange = useCallback(
		(open: boolean) => {
			if (!open) {
				onClose();
			}
		},
		[onClose],
	);

	const handleKeyDown = useCallback(
		(e: React.KeyboardEvent) => {
			if (isSubPaletteMode && e.key === "Escape" && onSubPaletteBack) {
				e.preventDefault();
				e.stopPropagation();
				onSubPaletteBack();
				return;
			}
			const mod = e.ctrlKey || e.metaKey;
			if (mod && e.key === "p") {
				e.preventDefault();
				e.stopPropagation();
				const el = e.currentTarget as HTMLElement;
				el.dispatchEvent(
					new KeyboardEvent("keydown", { key: "ArrowUp", bubbles: true, cancelable: true }),
				);
				return;
			}
			const commandId = getCommandIdForKeyboardEvent(e.nativeEvent);
			if (commandId) {
				const command = commands.find((c) => c.id === commandId);
				if (command) {
					e.preventDefault();
					e.stopPropagation();
					handleSelect(command);
				}
			}
		},
		[isSubPaletteMode, onSubPaletteBack, commands, handleSelect],
	);

	const groupedCommands = useMemo(() => groupCommands(commands), [commands]);
	// cmdk does not count forceMount items, so its empty state would show beside them.
	const hasForcedItems = useMemo(() => commands.some((command) => command.forceMount), [commands]);

	const footerHints = useMemo(
		() => (
			<div className="flex items-center gap-4 border-t border-border px-4 py-2">
				{FOOTER_HINTS.map((hint) => (
					<span key={hint.key} className="flex items-center gap-1.5 text-xs text-text-dim">
						<Kbd>{hint.key}</Kbd>
						<span>{hint.label}</span>
					</span>
				))}
			</div>
		),
		[],
	);

	return (
		<CommandDialog open={isOpen} onOpenChange={handleOpenChange}>
			<div onKeyDown={handleKeyDown}>
				{isSubPaletteMode && (
					<div className="flex items-center gap-2 px-3 py-2 border-b border-border">
						<button
							type="button"
							onClick={onSubPaletteBack}
							className="p-1 rounded hover:bg-accent/10 transition-colors"
							aria-label="Go back"
						>
							<ArrowLeft className="w-4 h-4 text-text-dim" />
						</button>
						<span className="text-sm font-medium text-text">{subPaletteTitle}</span>
					</div>
				)}
				<CommandInput
					placeholder={isSubPaletteMode ? `Search ${subPaletteTitle?.toLowerCase()}...` : placeholder}
					onValueChange={(value) => {
						setSearch(value);
						onSearchChange?.(value);
					}}
				/>
				<CommandList>
					{isSubPaletteMode ? (
						<>
							<CommandEmpty>No items found.</CommandEmpty>
							<CommandGroup>
								{subPaletteItems.map((item) => (
									<SubPaletteItemRow key={item.id} item={item} onSelect={handleSubPaletteSelect} />
								))}
							</CommandGroup>
						</>
					) : (
						<>
							{!hasForcedItems && (
								<CommandEmpty>
									<div className="flex flex-col items-center gap-1">
										<span>No commands found</span>
										<span className="text-xs text-text-dim">Try a different search term</span>
									</div>
								</CommandEmpty>
							)}
							{showRecent && (
								<CommandGroup heading="Recently used">
									{recentCommands.map((command) => (
										<CommandPaletteItem
											key={`recent-${command.id}`}
											command={command}
											onSelect={handleSelect}
										/>
									))}
								</CommandGroup>
							)}
							{Array.from(groupedCommands.entries()).map(([groupName, groupCmds]) => (
								<CommandGroup
									key={groupName}
									heading={groupName}
									forceMount={groupCmds.some((command) => command.forceMount)}
								>
									{groupCmds.map((command) => (
										<CommandPaletteItem key={command.id} command={command} onSelect={handleSelect} />
									))}
								</CommandGroup>
							))}
						</>
					)}
				</CommandList>
				{!isSubPaletteMode && footerHints}
			</div>
		</CommandDialog>
	);
};
