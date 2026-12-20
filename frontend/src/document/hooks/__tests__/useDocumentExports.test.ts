import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { exportBaseName, useDocumentExports } from "../useDocumentExports";

const { saveFileMock, exportDocumentMock, exportToPDFMock, notifyErrorMock, notifySuccessMock } =
	vi.hoisted(() => ({
		saveFileMock: vi.fn(async () => "/tmp/x.md"),
		exportDocumentMock: vi.fn(async () => {}),
		exportToPDFMock: vi.fn(async () => {}),
		notifyErrorMock: vi.fn(),
		notifySuccessMock: vi.fn(),
	}));

vi.mock("@wailsio/runtime", async (importOriginal) => ({
	...(await importOriginal<typeof import("@wailsio/runtime")>()),
	Dialogs: { SaveFile: saveFileMock },
}));

vi.mock("../../../../bindings/yanta/internal/document/service", () => ({
	ExportDocument: exportDocumentMock,
}));

vi.mock("../../../../bindings/yanta/internal/export/service", () => ({
	ExportToPDF: exportToPDFMock,
	ExportCanvasImage: vi.fn(),
}));

vi.mock("../../../shared/hooks", () => ({
	useNotification: () => ({
		success: notifySuccessMock,
		error: notifyErrorMock,
		info: vi.fn(),
		warning: vi.fn(),
	}),
}));

describe("exportBaseName", () => {
	it("keeps a normal title sanitized and lowercased", () => {
		expect(exportBaseName("My Diagram 2")).toBe("my_diagram_2");
	});

	it("collapses runs of separators and trims edges", () => {
		expect(exportBaseName("  Hello --- World!  ")).toBe("hello_world");
	});

	it("falls back to a default for an empty title (no bare dotfile)", () => {
		expect(exportBaseName("")).toBe("untitled");
		expect(exportBaseName("   ")).toBe("untitled");
	});

	it("falls back to a default for all-non-ASCII titles (no all-underscore name)", () => {
		expect(exportBaseName("日本語")).toBe("untitled");
		expect(exportBaseName("😀🎨")).toBe("untitled");
	});
});

describe("useDocumentExports flush", () => {
	beforeEach(() => {
		vi.clearAllMocks();
	});

	const render = (flushUnsaved: () => Promise<unknown>) =>
		renderHook(() =>
			useDocumentExports({ documentPath: "projects/@w/doc.json", documentTitle: "Doc", flushUnsaved }),
		).result;

	it("flushes unsaved edits before exporting markdown", async () => {
		const flushUnsaved = vi.fn(async () => {});
		const result = render(flushUnsaved);

		await act(async () => {
			await result.current.handleExportToMarkdown();
		});

		expect(exportDocumentMock).toHaveBeenCalledTimes(1);
		expect(flushUnsaved.mock.invocationCallOrder[0]).toBeLessThan(
			exportDocumentMock.mock.invocationCallOrder[0],
		);
		expect(notifySuccessMock).toHaveBeenCalledWith("Exported to /tmp/x.md");
	});

	it("flushes unsaved edits before exporting pdf", async () => {
		const flushUnsaved = vi.fn(async () => {});
		const result = render(flushUnsaved);

		await act(async () => {
			await result.current.handleExportToPDF();
		});

		expect(flushUnsaved.mock.invocationCallOrder[0]).toBeLessThan(
			exportToPDFMock.mock.invocationCallOrder[0],
		);
	});

	it("appends the extension when the dialog returns a bare path", async () => {
		saveFileMock.mockResolvedValueOnce("/tmp/notes").mockResolvedValueOnce("/tmp/notes");
		const result = render(async () => {});

		await act(async () => {
			await result.current.handleExportToMarkdown();
			await result.current.handleExportToPDF();
		});

		expect(exportDocumentMock).toHaveBeenCalledWith(
			expect.objectContaining({ OutputPath: "/tmp/notes.md" }),
		);
		expect(exportToPDFMock).toHaveBeenCalledWith(
			expect.objectContaining({ OutputPath: "/tmp/notes.pdf" }),
		);
	});

	it("keeps an existing extension regardless of case", async () => {
		saveFileMock.mockResolvedValueOnce("/tmp/Notes.PDF");
		const result = render(async () => {});

		await act(async () => {
			await result.current.handleExportToPDF();
		});

		expect(exportToPDFMock).toHaveBeenCalledWith(
			expect.objectContaining({ OutputPath: "/tmp/Notes.PDF" }),
		);
	});

	it("aborts the export when the flush fails", async () => {
		const result = render(async () => {
			throw new Error("Save failed");
		});

		await act(async () => {
			await result.current.handleExportToMarkdown();
		});

		expect(exportDocumentMock).not.toHaveBeenCalled();
		expect(notifyErrorMock).toHaveBeenCalledWith("Save failed");
		expect(notifySuccessMock).not.toHaveBeenCalled();
	});
});
