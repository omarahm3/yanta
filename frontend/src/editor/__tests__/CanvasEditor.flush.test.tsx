import { act, render, screen } from "@testing-library/react";
import type React from "react";
import { useEffect } from "react";
import { describe, expect, it, vi } from "vitest";
import type { ExcalidrawScene } from "../../shared/types/Document";
import { CanvasEditor } from "../CanvasEditor";

type ChangeHandler = (
	elements: unknown[],
	appState: Record<string, unknown>,
	files: Record<string, unknown>,
) => void;

const { captured, storeDataURLMock } = vi.hoisted(() => ({
	captured: { onChange: null as ChangeHandler | null },
	storeDataURLMock: vi.fn<(alias: string, dataURL: string) => Promise<string>>(),
}));

vi.mock("@excalidraw/excalidraw", () => {
	const fakeApi = {
		getSceneElements: () => [],
		getAppState: () => ({}),
		getFiles: () => ({}),
		updateScene: () => {},
	};
	const Excalidraw = ({
		onChange,
		excalidrawAPI,
	}: {
		onChange: ChangeHandler;
		excalidrawAPI: (api: typeof fakeApi) => void;
		children?: React.ReactNode;
	}) => {
		captured.onChange = onChange;
		useEffect(() => {
			excalidrawAPI(fakeApi);
		}, [excalidrawAPI]);
		return <div data-testid="excalidraw" />;
	};
	const MainMenu = Object.assign(({ children }: { children?: React.ReactNode }) => <>{children}</>, {
		Item: ({ children }: { children?: React.ReactNode }) => <>{children}</>,
		Separator: () => null,
	});
	return {
		CaptureUpdateAction: { NEVER: "NEVER" },
		convertToExcalidrawElements: vi.fn(),
		Excalidraw,
		exportToBlob: vi.fn(),
		exportToSvg: vi.fn(),
		hashElementsVersion: (elements: { version: number }[]) =>
			elements.reduce((sum, el) => sum + el.version, 0),
		MainMenu,
		restore: vi.fn(),
		viewportCoordsToSceneCoords: vi.fn(),
	};
});

vi.mock("../../../bindings/yanta/internal/asset/service", () => ({
	StoreDataURL: storeDataURLMock,
	ResolveDataURL: vi.fn(),
}));

vi.mock("../../../bindings/yanta/internal/system/service", () => ({
	ReadClipboardImage: vi.fn(),
}));

vi.mock("../../shared/hooks/useNotification", () => {
	const notification = { error: vi.fn() };
	return { useNotification: () => notification };
});

vi.mock("@wailsio/runtime", async (importOriginal) => ({
	...(await importOriginal<typeof import("@wailsio/runtime")>()),
	System: { Environment: () => Promise.resolve({ OS: "test" }) },
	Events: { On: () => () => {} },
}));

describe("CanvasEditor flush", () => {
	it("pushes the scene with the inline image before the asset store resolves", async () => {
		let resolveStore: (ref: string) => void = () => {};
		storeDataURLMock.mockImplementation(
			() =>
				new Promise<string>((resolve) => {
					resolveStore = resolve;
				}),
		);
		const onChange = vi.fn<(scene: ExcalidrawScene, assets: Record<string, string>) => void>();
		render(<CanvasEditor projectAlias="@work" onChange={onChange} />);
		await screen.findByTestId("excalidraw");

		const dataURL = "data:image/png;base64,AAAA";
		act(() => {
			captured.onChange?.(
				[{ id: "img", type: "image", fileId: "f1", version: 1 }],
				{},
				{ f1: { id: "f1", dataURL, mimeType: "image/png" } },
			);
		});

		expect(onChange).toHaveBeenCalledTimes(1);
		const [firstScene] = onChange.mock.calls[0];
		expect((firstScene.files as Record<string, { dataURL?: string }>).f1.dataURL).toBe(dataURL);
		expect(storeDataURLMock).toHaveBeenCalledWith("@work", dataURL);

		await act(async () => {
			resolveStore("assets/f1.png");
		});

		expect(onChange).toHaveBeenCalledTimes(2);
		const [secondScene, secondAssets] = onChange.mock.calls[1];
		const f1 = (secondScene.files as Record<string, { dataURL?: string; vaultRef?: string }>).f1;
		expect(f1.vaultRef).toBe("assets/f1.png");
		expect(f1.dataURL).toBeUndefined();
		expect(secondAssets).toEqual({ f1: "assets/f1.png" });
	});
});
