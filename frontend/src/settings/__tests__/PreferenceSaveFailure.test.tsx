import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
	getPreferencesOverrides,
	setPreferencesOverrides,
} from "../../shared/services/ConfigService";
import { usePreferencesStore } from "../../shared/stores/preferences.store";

vi.mock("../../shared/services/ConfigService", () => ({
	getPreferencesOverrides: vi.fn().mockResolvedValue({}),
	setPreferencesOverrides: vi.fn().mockRejectedValue(new Error("Save failed")),
}));

vi.mock("../../shared/utils/backendLogger", () => ({
	BackendLogger: {
		error: vi.fn(),
		info: vi.fn(),
		warn: vi.fn(),
	},
}));

describe("Preferences store save failure (MRG-365)", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		usePreferencesStore.setState({ overrides: {}, isLoading: false });
	});

	it("rethrows save errors so callers can handle them", async () => {
		const { result } = renderHook(() => usePreferencesStore());

		await act(async () => {
			await expect(result.current.saveOverrides({ appearance: { theme: "dark" } })).rejects.toThrow(
				"Save failed",
			);
		});
	});

	it("does not update overrides state when save fails", async () => {
		const { result } = renderHook(() => usePreferencesStore());

		await act(async () => {
			try {
				await result.current.saveOverrides({ appearance: { theme: "dark" } });
			} catch {
				// Expected to throw
			}
		});

		expect(result.current.overrides).toEqual({});
	});

	it("refuses to save when preferences never loaded", async () => {
		usePreferencesStore.setState({ overrides: null, isLoading: false });

		await expect(
			usePreferencesStore.getState().saveOverrides({ appearance: { theme: "dark" } }),
		).rejects.toThrow("Preferences not loaded");
		await expect(
			usePreferencesStore.getState().deleteShortcutOverride("global", "search"),
		).rejects.toThrow("Preferences not loaded");
		expect(setPreferencesOverrides).not.toHaveBeenCalled();
	});

	it("saves onto plugin state reloaded from the backend", async () => {
		usePreferencesStore.setState({
			overrides: { plugins: { __plugin_state: { enabled: { "x.plugin": false } } } },
			isLoading: false,
		});
		const backendPlugins = {
			__plugin_state: { enabled: { "x.plugin": true }, community_enabled: true },
		};
		vi.mocked(getPreferencesOverrides).mockResolvedValueOnce({ plugins: backendPlugins });
		vi.mocked(setPreferencesOverrides).mockResolvedValueOnce(undefined);

		await usePreferencesStore.getState().loadOverrides();
		await usePreferencesStore.getState().saveOverrides({ appearance: { theme: "dark" } });

		const payload = vi.mocked(setPreferencesOverrides).mock.calls.at(-1)?.[0];
		expect(payload?.plugins).toEqual(backendPlugins);
		expect(payload?.appearance?.theme).toBe("dark");
	});
});
