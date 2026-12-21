import { act, renderHook } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useResponsive } from "../useResponsive";

function resizeTo(width: number) {
	window.innerWidth = width;
	window.dispatchEvent(new Event("resize"));
	vi.advanceTimersByTime(16);
}

describe("useResponsive", () => {
	const initialWidth = window.innerWidth;

	beforeEach(() => {
		vi.useFakeTimers();
		window.innerWidth = 1000;
	});

	afterEach(() => {
		window.innerWidth = initialWidth;
	});

	it("re-renders only when the breakpoint changes", () => {
		let renders = 0;
		const { result } = renderHook(() => {
			renders++;
			return useResponsive();
		});
		const baseline = renders;

		act(() => {
			for (let w = 1001; w <= 1100; w++) resizeTo(w);
		});
		expect(renders).toBe(baseline);

		act(() => resizeTo(800));
		expect(renders).toBe(baseline + 1);
		expect(result.current.isBelowLg).toBe(true);
	});
});
