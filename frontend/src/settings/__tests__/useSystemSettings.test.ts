import { act, renderHook } from "@testing-library/react";
import { Events } from "@wailsio/runtime";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSystemSettings } from "../useSystemSettings";

vi.mock("../../../bindings/yanta/internal/system/service", () => ({
	GetHotkeyConfig: vi.fn(() => new Promise(() => {})),
	GetKeepInBackground: vi.fn(() => new Promise(() => {})),
	GetPlatform: vi.fn(() => new Promise(() => {})),
	GetStartHidden: vi.fn(() => new Promise(() => {})),
	GetSystemInfo: vi.fn(() => new Promise(() => {})),
	ReindexDatabase: vi.fn(),
	SetHotkeyConfig: vi.fn(),
	SetKeepInBackground: vi.fn(),
	SetStartHidden: vi.fn(),
}));

vi.mock("../../../bindings/yanta/internal/window/service", () => ({
	GetWindowMode: vi.fn(() => new Promise(() => {})),
	SetWindowMode: vi.fn(),
}));

vi.mock("../../shared/hooks", () => ({
	useNotification: () => ({ success: vi.fn(), error: vi.fn() }),
}));

type ProgressListener = (event: { data: unknown }) => void;

function progressListener(): ProgressListener {
	const call = vi.mocked(Events.On).mock.calls.find(([name]) => name === "reindex:progress");
	if (!call) throw new Error("reindex:progress listener not registered");
	return call[1] as unknown as ProgressListener;
}

describe("useSystemSettings reindex progress", () => {
	beforeEach(() => {
		vi.mocked(Events.On).mockClear();
	});

	it("reads the progress payload from event.data", () => {
		const { result } = renderHook(() => useSystemSettings());

		act(() => progressListener()({ data: { current: 3, total: 10, message: "Indexing" } }));

		expect(result.current.reindexProgress).toEqual({ current: 3, total: 10, message: "Indexing" });
	});

	it("throws on a malformed payload", () => {
		renderHook(() => useSystemSettings());

		expect(() => progressListener()({ data: { current: "3" } })).toThrow(/reindex:progress/);
	});
});
