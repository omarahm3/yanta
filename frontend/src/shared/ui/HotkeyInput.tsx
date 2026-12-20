import type React from "react";
import { useCallback, useEffect, useState } from "react";
import { useDialog } from "../stores/dialog.store";
import { cn } from "../utils/cn";

export interface HotkeyInputProps {
	label: string;
	value: string;
	onChange: (hotkey: string) => void;
	disabled?: boolean;
	placeholder?: string;
	className?: string;
}

/**
 * Modern hotkey input - click or press Enter/Space to start capturing, press keys
 * to set the hotkey immediately, Esc to cancel capturing.
 */
export const HotkeyInput: React.FC<HotkeyInputProps> = ({
	label,
	value,
	onChange,
	disabled = false,
	placeholder = "Click and press keys...",
	className,
}) => {
	const [isCapturing, setIsCapturing] = useState(false);
	const { openDialog, closeDialog } = useDialog();

	useEffect(() => {
		if (!isCapturing) return;
		openDialog();
		return closeDialog;
	}, [isCapturing, openDialog, closeDialog]);

	const buildHotkeyString = useCallback((e: React.KeyboardEvent): string | null => {
		const parts: string[] = [];

		// Add modifiers in consistent order
		if (e.ctrlKey) parts.push("Ctrl");
		if (e.altKey) parts.push("Alt");
		if (e.shiftKey) parts.push("Shift");
		if (e.metaKey) parts.push("Win");

		// Get the actual key (ignore modifier-only presses)
		const key = e.key;
		if (["Control", "Alt", "Shift", "Meta"].includes(key)) {
			return null; // Still pressing modifiers, wait for actual key
		}

		// Normalize key names
		let keyName = key;
		if (key === " ") keyName = "Space";
		else if (key.length === 1) keyName = key.toUpperCase();
		else if (key === "Escape")
			return null; // Esc is for reset, not for hotkey
		else if (key === "Enter") return null; // Enter is for confirm

		parts.push(keyName);

		return parts.join("+");
	}, []);

	const handleKeyDown = useCallback(
		(e: React.KeyboardEvent) => {
			if (disabled) return;
			if (e.key === "Tab" && !e.ctrlKey && !e.altKey && !e.metaKey) return;

			if (!isCapturing) {
				if (e.key === "Enter" || e.key === " ") {
					e.preventDefault();
					setIsCapturing(true);
				}
				return;
			}

			e.preventDefault();
			e.stopPropagation();

			if (e.key === "Escape" || e.key === "Enter") {
				setIsCapturing(false);
				return;
			}

			const hotkey = buildHotkeyString(e);
			if (hotkey) {
				onChange(hotkey);
				setIsCapturing(false);
			}
		},
		[disabled, isCapturing, onChange, buildHotkeyString],
	);

	const handleBlur = useCallback(() => {
		setIsCapturing(false);
	}, []);

	const displayValue = isCapturing ? "Press keys..." : value || placeholder;

	return (
		<div
			role="button"
			aria-label={`Shortcut for ${label}: ${value || "not set"}`}
			tabIndex={disabled ? -1 : 0}
			onKeyDown={handleKeyDown}
			onClick={() => {
				if (!disabled) setIsCapturing(true);
			}}
			onBlur={handleBlur}
			className={cn(
				"px-3 py-2 rounded border font-mono text-sm cursor-pointer select-none transition-all",
				"focus:outline-none focus:ring-2 focus:ring-accent/50",
				isCapturing
					? "border-accent bg-accent/10 backdrop-blur-sm text-accent"
					: "border-glass-border bg-glass-bg/20 backdrop-blur-sm text-text hover:border-text-dim",
				disabled && "opacity-50 cursor-not-allowed",
				!value && !isCapturing && "text-text-dim",
				className,
			)}
		>
			{displayValue}
			{isCapturing && <span className="ml-2 text-xs text-text-dim">(Esc to cancel)</span>}
		</div>
	);
};
