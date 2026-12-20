import { afterEach, describe, expect, it } from "vitest";
import { formatShortcutKeyForDisplay, parseDisplayKeyToConfigKey } from "../shortcuts";

const setPlatform = (platform: string) => {
	Object.defineProperty(window.navigator, "platform", { value: platform, configurable: true });
};

afterEach(() => {
	setPlatform("Win32");
});

describe.each([
	{ platform: "MacIntel", modShiftK: "⌘⇧K", ctrlEnter: "^↩" },
	{ platform: "Win32", modShiftK: "Ctrl+Shift+K", ctrlEnter: "Ctrl+ENTER" },
	{ platform: "Linux x86_64", modShiftK: "Ctrl+Shift+K", ctrlEnter: "Ctrl+ENTER" },
])("formatShortcutKeyForDisplay on $platform", ({ platform, modShiftK, ctrlEnter }) => {
	it("formats modifiers for the current platform", () => {
		setPlatform(platform);
		expect(formatShortcutKeyForDisplay("mod+shift+K")).toBe(modShiftK);
		expect(formatShortcutKeyForDisplay("ctrl+Enter")).toBe(ctrlEnter);
	});
});

describe("parseDisplayKeyToConfigKey", () => {
	it.each([
		["Win+Shift+K", "darwin", "mod+shift+K"],
		["Ctrl+K", "darwin", "ctrl+K"],
		["Ctrl+K", "linux", "mod+K"],
		["Win+Space", "windows", "meta+ "],
	])("%s on %s -> %s", (display, platform, expected) => {
		expect(parseDisplayKeyToConfigKey(display, platform)).toBe(expected);
	});
});
