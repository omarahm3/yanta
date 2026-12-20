import { act, renderHook } from "@testing-library/react";
import { afterEach, describe, expect, it, vi } from "vitest";
import { useHotkey } from "../hooks";
import { HotkeyProvider, useHotkeyContext } from "./HotkeyContext";

const pressHelp = (target: EventTarget) =>
	target.dispatchEvent(new KeyboardEvent("keydown", { key: "?", shiftKey: true, bubbles: true }));

describe("HotkeyProvider", () => {
	afterEach(() => {
		document.body.innerHTML = "";
	});

	it("dispatches a shift+/ capture hotkey for a real '?' keydown", () => {
		const handler = vi.fn();
		renderHook(() => useHotkey({ key: "shift+/", capture: true, handler }), {
			wrapper: HotkeyProvider,
		});

		pressHelp(document.body);

		expect(handler).toHaveBeenCalledTimes(1);
	});

	it("does not dispatch shift+/ from a node nested inside a contenteditable", () => {
		const handler = vi.fn();
		renderHook(() => useHotkey({ key: "shift+/", capture: true, handler }), {
			wrapper: HotkeyProvider,
		});
		const editor = document.createElement("div");
		editor.setAttribute("contenteditable", "true");
		const span = document.createElement("span");
		editor.appendChild(span);
		document.body.appendChild(editor);

		pressHelp(span);

		expect(handler).not.toHaveBeenCalled();
	});

	it("keeps the context value identity stable across registrations", () => {
		const { result } = renderHook(() => useHotkeyContext(), { wrapper: HotkeyProvider });
		const first = result.current;

		act(() => {
			result.current.register({ key: "k", handler: vi.fn() });
		});

		expect(result.current).toBe(first);
		expect(result.current.getRegisteredHotkeys().map((h) => h.key)).toEqual(["k"]);
	});
});
