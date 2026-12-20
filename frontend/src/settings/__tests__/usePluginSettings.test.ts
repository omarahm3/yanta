import { act, renderHook, waitFor } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { usePreferencesStore } from "../../shared/stores/preferences.store";
import { usePluginSettings } from "../usePluginSettings";

const { pluginBindings } = vi.hoisted(() => ({
	pluginBindings: {
		GetCommunityPluginsEnabled: vi.fn(async () => true),
		GetPluginDirectory: vi.fn(async () => "/plugins"),
		InstallFromDirectory: vi.fn(async () => ({})),
		ListInstalled: vi.fn(async () => []),
		SetCommunityPluginsEnabled: vi.fn(async () => {}),
		SetPluginEnabled: vi.fn(async () => {}),
		Uninstall: vi.fn(async () => {}),
	},
}));

vi.mock("../../../bindings/yanta/internal/plugins/wailsservice", () => pluginBindings);
vi.mock("../../../bindings/yanta/internal/system/service", () => ({
	OpenDirectoryDialogWithTitle: vi.fn(async () => ""),
}));
vi.mock("../../shared/hooks", () => ({
	useNotification: () => ({ success: vi.fn(), error: vi.fn() }),
}));

describe("usePluginSettings preference reload", () => {
	const loadOverrides = vi.fn(async () => {});

	beforeEach(() => {
		vi.clearAllMocks();
		usePreferencesStore.setState({ loadOverrides });
	});

	it("reloads preferences after backend plugin writes", async () => {
		const { result } = renderHook(() => usePluginSettings());
		await waitFor(() => expect(result.current.isLoading).toBe(false));
		loadOverrides.mockClear();

		await act(() => result.current.setPluginEnabled("x.plugin", true));
		expect(pluginBindings.SetPluginEnabled).toHaveBeenCalledWith("x.plugin", true);
		expect(loadOverrides).toHaveBeenCalledTimes(1);

		await act(() => result.current.setCommunityPluginsEnabled(true));
		expect(loadOverrides).toHaveBeenCalledTimes(2);

		await act(() => result.current.uninstallPlugin("x.plugin"));
		expect(loadOverrides).toHaveBeenCalledTimes(3);
	});
});
