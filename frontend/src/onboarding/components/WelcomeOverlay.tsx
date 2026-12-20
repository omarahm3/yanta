import type React from "react";
import { useCallback } from "react";
import { formatShortcutKeyForDisplay } from "@/config/shortcuts";
import { getMergedConfig } from "@/shared/stores/preferences.store";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "../../shared/ui/dialog";
import { cn } from "../../shared/utils/cn";
import { useOnboarding } from "../hooks";

export interface WelcomeOverlayProps {
	className?: string;
}

interface ShortcutBadgeProps {
	keys: string[];
	label: string;
}

function splitFormattedShortcut(formatted: string): string[] {
	if (formatted.includes("+")) return formatted.split("+");
	const parts: string[] = [];
	let current = "";
	for (const ch of formatted) {
		if ("⌘⇧⌥^".includes(ch)) {
			if (current) parts.push(current);
			parts.push(ch);
			current = "";
		} else {
			current += ch;
		}
	}
	if (current) parts.push(current);
	return parts;
}

const ShortcutBadge: React.FC<ShortcutBadgeProps> = ({ keys, label }) => {
	return (
		<div className="flex items-center gap-4 p-4 rounded-lg bg-glass-bg/20 backdrop-blur-sm border border-glass-border">
			<div className="flex items-center gap-1">
				{keys.map((key, index) => (
					<span key={key}>
						{index > 0 && <span className="text-text-dim mx-1">+</span>}
						<kbd className="inline-flex items-center justify-center min-w-[2rem] h-8 px-2 text-sm font-mono font-semibold rounded bg-glass-bg/30 backdrop-blur-sm border border-glass-border text-accent">
							{key}
						</kbd>
					</span>
				))}
			</div>
			<span className="text-text">{label}</span>
		</div>
	);
};

export const WelcomeOverlay: React.FC<WelcomeOverlayProps> = ({ className }) => {
	const { shouldShowWelcome, dismissWelcome } = useOnboarding();

	const handleOpenChange = useCallback(
		(open: boolean) => {
			if (!open) dismissWelcome();
		},
		[dismissWelcome],
	);

	return (
		<Dialog open={shouldShowWelcome} onOpenChange={handleOpenChange}>
			<DialogContent
				showCloseButton={false}
				onInteractOutside={(event) => event.preventDefault()}
				data-testid="welcome-overlay"
				className={cn(
					"block max-w-md sm:max-w-md p-8 bg-glass-bg/80 backdrop-blur-xl border-glass-border shadow-2xl",
					className,
				)}
			>
				<div className="text-center mb-6">
					<DialogTitle className="text-2xl font-bold leading-normal text-text-bright mb-2">
						Welcome to YANTA
					</DialogTitle>
					<DialogDescription className="text-base text-text-dim">
						Your keyboard-first note-taking companion
					</DialogDescription>
				</div>

				<div className="space-y-3 mb-6">
					<ShortcutBadge
						keys={splitFormattedShortcut(
							formatShortcutKeyForDisplay(getMergedConfig().shortcuts.global.commandPalette.key),
						)}
						label="Open Command Palette"
					/>
					<ShortcutBadge keys={["?"]} label="View All Shortcuts" />
				</div>

				<p className="text-sm text-text-dim text-center mb-6">
					The command palette shows keyboard shortcuts for each action.
				</p>

				<button
					type="button"
					onClick={dismissWelcome}
					className="w-full btn btn-primary py-3 text-base font-semibold"
					data-testid="welcome-dismiss-button"
				>
					Got it, let's start
				</button>
			</DialogContent>
		</Dialog>
	);
};
