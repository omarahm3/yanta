import { act, render, screen, waitFor } from "@testing-library/react";
import type React from "react";
import { useEffect } from "react";
import { describe, expect, it, vi } from "vitest";
import { CanvasEditor } from "../CanvasEditor";

const { addFiles, handlers, notifyError, notification, readClipboardImageMock } = vi.hoisted(() => {
	const notifyError = vi.fn();
	return {
		addFiles: vi.fn(),
		handlers: new Map<string, (event: { data: unknown }) => void>(),
		notifyError,
		notification: { error: notifyError },
		readClipboardImageMock: vi.fn<() => Promise<string>>(),
	};
});

vi.mock("@excalidraw/excalidraw", () => {
	const fakeApi = {
		getSceneElements: () => [],
		getAppState: () => ({}),
		getFiles: () => ({}),
		updateScene: () => {},
		addFiles,
	};
	const Excalidraw = ({
		excalidrawAPI,
	}: {
		excalidrawAPI: (api: typeof fakeApi) => void;
		children?: React.ReactNode;
	}) => {
		useEffect(() => {
			excalidrawAPI(fakeApi);
		}, [excalidrawAPI]);
		return <div data-testid="excalidraw" tabIndex={-1} />;
	};
	const MainMenu = Object.assign(({ children }: { children?: React.ReactNode }) => <>{children}</>, {
		Item: ({ children }: { children?: React.ReactNode }) => <>{children}</>,
		Separator: () => null,
	});
	return {
		CaptureUpdateAction: { IMMEDIATELY: "IMMEDIATELY", NEVER: "NEVER" },
		convertToExcalidrawElements: vi.fn(() => []),
		Excalidraw,
		exportToBlob: vi.fn(),
		exportToSvg: vi.fn(),
		hashElementsVersion: () => 0,
		MainMenu,
		restore: vi.fn(),
		viewportCoordsToSceneCoords: vi.fn(() => ({ x: 0, y: 0 })),
	};
});

vi.mock("../../../bindings/yanta/internal/asset/service", () => ({
	StoreDataURL: vi.fn(),
	ResolveDataURL: vi.fn(),
}));

vi.mock("../../../bindings/yanta/internal/system/service", () => ({
	ReadClipboardImage: readClipboardImageMock,
	LogFromFrontend: vi.fn(() => Promise.resolve()),
}));

vi.mock("../../shared/hooks/useNotification", () => ({
	useNotification: () => notification,
}));

vi.mock("@wailsio/runtime", async (importOriginal) => ({
	...(await importOriginal<typeof import("@wailsio/runtime")>()),
	System: { Environment: () => Promise.resolve({ OS: "linux" }) },
	Events: {
		On: (name: string, handler: (event: { data: unknown }) => void) => {
			handlers.set(name, handler);
			return () => handlers.delete(name);
		},
	},
}));

class LoadedImage {
	onload: (() => void) | null = null;
	onerror: (() => void) | null = null;
	naturalWidth = 10;
	naturalHeight = 10;
	set src(_value: string) {
		queueMicrotask(() => this.onload?.());
	}
}

describe("CanvasEditor OS file drop", () => {
	it("inserts dropped images that land on this canvas", async () => {
		vi.stubGlobal("Image", LoadedImage);
		render(<CanvasEditor projectAlias="@work" />);
		const canvas = await screen.findByTestId("excalidraw");
		await waitFor(() => expect(handlers.has("yanta/files-dropped")).toBe(true));
		Object.defineProperty(document, "elementFromPoint", {
			value: () => canvas,
			configurable: true,
		});

		const dataURL = "data:image/png;base64,AAAA";
		act(() => {
			handlers.get("yanta/files-dropped")?.({
				data: { x: 5, y: 5, files: [{ name: "a.png", mime: "image/png", dataURL }] },
			});
		});

		await waitFor(() =>
			expect(addFiles).toHaveBeenCalledWith([expect.objectContaining({ dataURL })]),
		);
	});
});

describe("CanvasEditor Linux paste", () => {
	it("toasts the backend error when the native clipboard read fails", async () => {
		readClipboardImageMock.mockRejectedValue(
			new Error("no clipboard tool found; install wl-clipboard (Wayland) or xclip (X11)"),
		);
		render(<CanvasEditor projectAlias="@work" />);
		const canvas = await screen.findByTestId("excalidraw");
		await waitFor(() => expect(handlers.has("native:ctrl-v")).toBe(true));

		canvas.focus();
		act(() => {
			handlers.get("native:ctrl-v")?.({ data: null });
		});

		await waitFor(() =>
			expect(notifyError).toHaveBeenCalledWith(expect.stringContaining("wl-clipboard")),
		);
	});
});
