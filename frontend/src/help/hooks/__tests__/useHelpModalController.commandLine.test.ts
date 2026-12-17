import { renderHook, waitFor } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";

const mockState = vi.hoisted(() => ({ commandLineEnabled: false }));

vi.mock("../useHelp", () => ({
	useHelp: () => ({
		isOpen: true,
		closeHelp: vi.fn(),
		pageCommands: [],
		pageName: "Documents",
	}),
}));

vi.mock("../../../hotkeys", () => ({
	useHotkeyContext: () => ({ getRegisteredHotkeys: () => [] }),
}));

vi.mock("@/config/usePreferencesOverrides", () => ({
	useMergedConfig: () => ({
		timeouts: { helpAnnounceDelayMs: 0, focusRestoreMs: 0 },
		shortcuts: {
			global: {},
			sidebar: {},
			dashboard: { newDocument: { key: "mod+N", description: "New" } },
			document: { save: { key: "mod+S", description: "Save" } },
			journal: {
				prevDay: { key: "left", description: "Prev" },
				nextDay: { key: "right", description: "Next" },
			},
		},
	}),
}));

vi.mock("../../../shared/hooks/useLifoEscape", () => ({
	useLifoEscape: vi.fn(),
}));

vi.mock("../../../../bindings/yanta/internal/system/service", () => ({
	IsCommandLineEnabled: () => Promise.resolve(mockState.commandLineEnabled),
}));

import { useHelpModalController } from "../useHelpModalController";

describe("useHelpModalController global commands gating", () => {
	it("hides global command-line commands when the feature flag is off", async () => {
		mockState.commandLineEnabled = false;
		const { result } = renderHook(() => useHelpModalController());
		await waitFor(() => {
			expect(result.current.filteredGlobalCommands).toHaveLength(0);
		});
	});

	it("shows global command-line commands when the feature flag is on", async () => {
		mockState.commandLineEnabled = true;
		const { result } = renderHook(() => useHelpModalController());
		await waitFor(() => {
			expect(result.current.filteredGlobalCommands.length).toBeGreaterThan(0);
		});
		expect(result.current.filteredGlobalCommands.map((c) => c.command)).toContain("switch @alias");
	});
});
