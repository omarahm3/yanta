import { useMergedConfig } from "@/config/usePreferencesOverrides";
import { useHelp } from "../../help";
import { useHotkey } from "../../hotkeys";

export function useHelpHotkey(): void {
	const { openHelp } = useHelp();
	const { shortcuts } = useMergedConfig();
	useHotkey({
		...shortcuts.global.help,
		handler: (e) => {
			// Capture phase + stopImmediatePropagation so the canvas's Excalidraw
			// (which binds a global document keydown via handleKeyboardGlobally) never
			// sees "?" and opens its own shortcuts dialog. Without this, "?" triggered
			// both YANTA help and Excalidraw help.
			e.preventDefault();
			e.stopImmediatePropagation();
			openHelp();
		},
		allowInInput: false,
		capture: true,
	});
}
