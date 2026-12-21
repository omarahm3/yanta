import { beforeEach, describe, expect, it, vi } from "vitest";
import type { PreferencesOverrides } from "@/config/preferences";
import { usePreferencesStore } from "../preferences.store";

const { setPreferencesOverridesMock } = vi.hoisted(() => ({
	setPreferencesOverridesMock: vi.fn<(overrides: PreferencesOverrides) => Promise<void>>(),
}));

vi.mock("../../services/ConfigService", () => ({
	getPreferencesOverrides: vi.fn(),
	setPreferencesOverrides: setPreferencesOverridesMock,
}));

vi.mock("../../utils/backendLogger", () => ({
	BackendLogger: { error: vi.fn(), info: vi.fn(), warn: vi.fn() },
}));

describe("preferences store writes", () => {
	beforeEach(() => {
		setPreferencesOverridesMock.mockReset();
		usePreferencesStore.setState({ overrides: {}, isLoading: false });
	});

	it("keeps both changes when two saves overlap", async () => {
		const resolvers: Array<() => void> = [];
		setPreferencesOverridesMock.mockImplementation(
			() =>
				new Promise<void>((resolve) => {
					resolvers.push(resolve);
				}),
		);

		const { saveOverrides } = usePreferencesStore.getState();
		const first = saveOverrides({ appearance: { theme: "dark" } });
		const second = saveOverrides({ layout: { maxPanes: 4 } });

		await vi.waitFor(() => expect(resolvers).toHaveLength(1));
		resolvers[0]();
		await vi.waitFor(() => expect(resolvers).toHaveLength(2));
		resolvers[1]();
		await Promise.all([first, second]);

		const lastPayload = setPreferencesOverridesMock.mock.calls.at(-1)?.[0];
		expect(lastPayload?.appearance?.theme).toBe("dark");
		expect(lastPayload?.layout?.maxPanes).toBe(4);
		const stored = usePreferencesStore.getState().overrides;
		expect(stored?.appearance?.theme).toBe("dark");
		expect(stored?.layout?.maxPanes).toBe(4);
	});

	it("does not resurrect a shortcut deleted while a save is in flight", async () => {
		usePreferencesStore.setState({
			overrides: { shortcuts: { global: { search: "mod+p" } } },
			isLoading: false,
		});
		const resolvers: Array<() => void> = [];
		setPreferencesOverridesMock.mockImplementation(
			() =>
				new Promise<void>((resolve) => {
					resolvers.push(resolve);
				}),
		);

		const { deleteShortcutOverride, saveOverrides } = usePreferencesStore.getState();
		const deletion = deleteShortcutOverride("global", "search");
		const save = saveOverrides({ appearance: { theme: "light" } });

		await vi.waitFor(() => expect(resolvers).toHaveLength(1));
		resolvers[0]();
		await vi.waitFor(() => expect(resolvers).toHaveLength(2));
		resolvers[1]();
		await Promise.all([deletion, save]);

		const stored = usePreferencesStore.getState().overrides;
		expect(stored?.shortcuts?.global?.search).toBeUndefined();
		expect(stored?.appearance?.theme).toBe("light");
	});

	it("still runs later writes after an earlier one fails", async () => {
		setPreferencesOverridesMock.mockRejectedValueOnce(new Error("disk full"));
		setPreferencesOverridesMock.mockResolvedValueOnce(undefined);

		const { saveOverrides } = usePreferencesStore.getState();
		const failing = saveOverrides({ appearance: { theme: "dark" } });
		const next = saveOverrides({ layout: { maxPanes: 3 } });

		await expect(failing).rejects.toThrow("disk full");
		await next;
		expect(usePreferencesStore.getState().overrides?.layout?.maxPanes).toBe(3);
	});
});
