import type React from "react";
import { HotkeyInput } from "./HotkeyInput";
import { Toggle } from "./Toggle";

export interface HotkeyEditorProps {
	label: string;
	value: string;
	enabled: boolean;
	onValueChange: (hotkey: string) => void;
	onEnabledChange: (enabled: boolean) => void;
	error?: string;
	disabled?: boolean;
}

/**
 * Hotkey editor with enable toggle and modern key capture input.
 * Click the input, press your desired hotkey to save it, Esc to cancel.
 */
export const HotkeyEditor: React.FC<HotkeyEditorProps> = ({
	label,
	value,
	enabled,
	onValueChange,
	onEnabledChange,
	error,
	disabled = false,
}) => {
	return (
		<div className="space-y-3">
			{/* Enable/Disable toggle */}
			<div className="flex items-center justify-between">
				<div>
					<div className="text-sm text-text">Enable hotkey</div>
					{value && (
						<div className="text-xs text-text-dim">
							Current: <span className="font-mono text-text-bright">{value}</span>
						</div>
					)}
				</div>
				<Toggle
					label="Enable hotkey"
					checked={enabled}
					onChange={onEnabledChange}
					disabled={disabled}
				/>
			</div>

			{/* Hotkey input (only shown when enabled) */}
			{enabled && (
				<HotkeyInput
					label={label}
					value={value}
					onChange={onValueChange}
					disabled={disabled}
					placeholder="Click and press keys..."
				/>
			)}

			{/* Error message */}
			{error && (
				<div className="text-xs text-red-400 bg-red-900/10 backdrop-blur-sm p-2 rounded border border-red-800/30">
					{error}
				</div>
			)}
		</div>
	);
};
