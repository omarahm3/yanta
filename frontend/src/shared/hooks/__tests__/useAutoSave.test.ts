import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { flushAllDirty, useAutoSave } from "../useAutoSave";

vi.mock("@/shared/stores/preferences.store", () => ({
	useMergedConfig: () => ({
		timeouts: {
			autoSaveDebounceMs: 100,
			autoSaveMaxRetries: 3,
			autoSaveRetryBaseMs: 50,
			savedStateDisplayMs: 100,
		},
	}),
}));

describe("useAutoSave lost-update race (P1.1)", () => {
	it("saves edits that arrive while a save is in flight", async () => {
		vi.useFakeTimers();

		let resolveFirstSave: (() => void) | undefined;
		const onSave = vi
			.fn()
			.mockImplementationOnce(
				() =>
					new Promise<void>((resolve) => {
						resolveFirstSave = resolve;
					}),
			)
			.mockResolvedValue(undefined);

		const { result, rerender } = renderHook(
			({ value }) =>
				useAutoSave({ value, onSave, delay: 100, isInitialized: true, compareKey: value }),
			{ initialProps: { value: "v0" } },
		);

		// Establish the saved baseline at "v0" (ready transition false -> true is
		// simulated by the isInitialized effect on first render with a stable value).
		rerender({ value: "v0" });

		// First edit -> debounced save starts and blocks in flight.
		rerender({ value: "v1" });
		await act(async () => {
			await vi.advanceTimersByTimeAsync(100);
		});
		expect(onSave).toHaveBeenCalledTimes(1);

		// Second edit arrives WHILE the first save is still in flight.
		rerender({ value: "v2" });

		// Complete the in-flight save (it persisted "v1").
		await act(async () => {
			resolveFirstSave?.();
			await vi.advanceTimersByTimeAsync(0);
		});

		// The follow-up save for "v2" must fire — otherwise the edit is lost.
		await act(async () => {
			await vi.advanceTimersByTimeAsync(100);
		});
		expect(onSave).toHaveBeenCalledTimes(2);

		await act(async () => {
			await vi.advanceTimersByTimeAsync(0);
		});
		expect(result.current.hasUnsavedChanges).toBe(false);
	});
});

describe("useAutoSave initialization gate", () => {
	it("uninitialized instance is clean and never saves", async () => {
		const onSave = vi.fn().mockResolvedValue(undefined);
		const { result, rerender } = renderHook(
			({ isInitialized }) =>
				useAutoSave({
					value: "default-form",
					onSave,
					delay: 100,
					isInitialized,
					compareKey: "default-form",
				}),
			{ initialProps: { isInitialized: false } },
		);

		expect(result.current.hasUnsavedChanges).toBe(false);
		await act(async () => {
			await result.current.saveNow();
			await flushAllDirty();
		});
		expect(onSave).not.toHaveBeenCalled();

		rerender({ isInitialized: true });
		expect(result.current.hasUnsavedChanges).toBe(false);
		expect(onSave).not.toHaveBeenCalled();
	});
});

describe("flushAllDirty", () => {
	it("waits for the in-flight save and persists newer edits", async () => {
		vi.useFakeTimers();
		let resolveFirstSave: (() => void) | undefined;
		const savedValues: string[] = [];
		let currentValue = "v0";
		const onSave = vi.fn(async () => {
			savedValues.push(currentValue);
			if (savedValues.length === 1) {
				await new Promise<void>((resolve) => {
					resolveFirstSave = resolve;
				});
			}
		});

		const { result, rerender } = renderHook(
			({ value, isInitialized }) =>
				useAutoSave({ value, onSave, delay: 100, isInitialized, compareKey: value }),
			{ initialProps: { value: "v0", isInitialized: false } },
		);
		rerender({ value: "v0", isInitialized: true });

		currentValue = "v1";
		rerender({ value: "v1", isInitialized: true });
		await act(async () => {
			await vi.advanceTimersByTimeAsync(100);
		});
		expect(onSave).toHaveBeenCalledTimes(1);

		currentValue = "v2";
		rerender({ value: "v2", isInitialized: true });

		let settled = false;
		const flush = flushAllDirty().then(() => {
			settled = true;
		});
		await act(async () => {
			resolveFirstSave?.();
			await flush;
		});

		expect(settled).toBe(true);
		expect(savedValues).toEqual(["v1", "v2"]);
		expect(result.current.hasUnsavedChanges).toBe(false);
		vi.useRealTimers();
	});

	it("rejects when the final save fails, without scheduling retries", async () => {
		vi.useFakeTimers();
		const onSave = vi.fn(async () => {
			throw new Error("disk full");
		});

		const { rerender } = renderHook(
			({ value, isInitialized }) =>
				useAutoSave({ value, onSave, delay: 10_000, isInitialized, compareKey: value }),
			{ initialProps: { value: "v0", isInitialized: false } },
		);
		rerender({ value: "v0", isInitialized: true });
		rerender({ value: "v1", isInitialized: true });

		let caught: unknown;
		await act(async () => {
			await flushAllDirty().catch((err: unknown) => {
				caught = err;
			});
		});

		expect(caught).toBeInstanceOf(AggregateError);
		expect((caught as AggregateError).errors).toEqual([new Error("disk full")]);
		expect(onSave).toHaveBeenCalledTimes(1);
		await act(async () => {
			await vi.advanceTimersByTimeAsync(5_000);
		});
		expect(onSave).toHaveBeenCalledTimes(1);
		vi.useRealTimers();
	});
});
