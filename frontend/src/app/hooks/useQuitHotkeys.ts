import { useMergedConfig } from "@/config/usePreferencesOverrides";
import { BackgroundQuit, ForceQuit } from "../../../bindings/yanta/internal/system/service";
import { useHotkey } from "../../hotkeys";

export function useQuitHotkeys(): void {
	const { shortcuts } = useMergedConfig();
	useHotkey({
		...shortcuts.global.quit,
		capture: true,
		handler: (e) => {
			e.preventDefault();
			BackgroundQuit();
		},
		allowInInput: true,
	});

	useHotkey({
		...shortcuts.global.forceQuit,
		capture: true,
		handler: (e) => {
			e.preventDefault();
			ForceQuit();
		},
		allowInInput: true,
	});
}
