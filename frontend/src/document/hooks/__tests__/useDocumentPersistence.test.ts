import { act, renderHook, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { Project } from "../../../shared/types/Project";
import { useDocumentPersistence } from "../useDocumentPersistence";

const { saveMock, loggerErrorMock, compareKeys } = vi.hoisted(() => ({
	saveMock: vi.fn(async () => "/path/to/doc"),
	loggerErrorMock: vi.fn(),
	compareKeys: [] as string[],
}));

vi.mock("../../../shared/hooks", async (importOriginal) => {
	const actual = await importOriginal<typeof import("../../../shared/hooks")>();
	return {
		...actual,
		useAutoSave: <T>(config: Parameters<typeof actual.useAutoSave<T>>[0]) => {
			compareKeys.push(config.compareKey ?? "");
			return actual.useAutoSave(config);
		},
	};
});

vi.mock("../useDocumentSaver", () => ({
	useAutoDocumentSaver: () => ({ save: saveMock, isSaving: false }),
}));

vi.mock("../../../shared/utils/backendLogger", async (importOriginal) => {
	const actual = await importOriginal<typeof import("../../../shared/utils/backendLogger")>();
	return { ...actual, BackendLogger: { ...actual.BackendLogger, error: loggerErrorMock } };
});

vi.mock("../../../shared/services/DocumentService", () => ({
	DocumentServiceWrapper: { getHash: vi.fn(async () => "new-hash") },
}));

type Props = Parameters<typeof useDocumentPersistence>[0];

const mockProject: Project = {
	id: "test-id",
	alias: "test-project",
	name: "Test Project",
	startDate: "2024-01-01",
	createdAt: "2024-01-01T00:00:00Z",
	updatedAt: "2024-01-01T00:00:00Z",
};

const mockFormData: Props["formData"] = {
	title: "Test Document",
	blocks: [],
	tags: ["test"],
	kind: "document",
};

const baseProps = (overrides: Partial<Props> = {}): Props => ({
	formData: mockFormData,
	hasChanges: true,
	currentProject: mockProject,
	documentPath: "/test/doc",
	documentProjectAlias: "test-project",
	isEditMode: true,
	isLoading: false,
	shouldAutoSave: false,
	resetChanges: vi.fn(),
	onAutoSaveComplete: vi.fn(),
	isEditorReady: true,
	documentHash: "hash-1",
	...overrides,
});

describe("useDocumentPersistence", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		saveMock.mockImplementation(async () => "/path/to/doc");
	});

	afterEach(() => {
		vi.restoreAllMocks();
	});

	describe("Auto-save behavior", () => {
		it("should save automatically without notifications", async () => {
			const props = baseProps();
			const consoleErrorSpy = vi.spyOn(console, "error");

			const { result } = renderHook(() => useDocumentPersistence(props));

			await act(async () => {
				await result.current.autoSave.saveNow();
			});

			await waitFor(() => {
				expect(props.resetChanges).toHaveBeenCalled();
			});

			expect(consoleErrorSpy).not.toHaveBeenCalled();
			consoleErrorSpy.mockRestore();
		});

		it("should prevent concurrent saves", async () => {
			const props = baseProps();
			const { result } = renderHook(() => useDocumentPersistence(props));

			const save1 = result.current.autoSave.saveNow();
			const save2 = result.current.autoSave.saveNow();
			const save3 = result.current.autoSave.saveNow();

			await act(async () => {
				await Promise.all([save1, save2, save3]);
			});

			expect(props.resetChanges).toHaveBeenCalled();
		});

		it("never saves before the editor is ready", async () => {
			const props = baseProps({ isEditorReady: false });
			const { result } = renderHook(() => useDocumentPersistence(props));

			expect(result.current.autoSave.hasUnsavedChanges).toBe(false);
			await act(async () => {
				await result.current.autoSave.saveNow();
			});

			expect(saveMock).not.toHaveBeenCalled();
		});

		it("refuses to save an existing document whose hash is not loaded", async () => {
			const props = baseProps({ documentHash: null });
			const { result } = renderHook(() => useDocumentPersistence(props));

			await act(async () => {
				await result.current.autoSave.saveNow();
			});

			expect(saveMock).not.toHaveBeenCalled();
			expect(props.resetChanges).not.toHaveBeenCalled();
			expect(result.current.autoSave.saveState).not.toBe("saved");
		});

		it("propagates save errors and does not reset changes", async () => {
			const props = baseProps();
			saveMock.mockRejectedValueOnce(new Error("Save failed"));
			const { result } = renderHook(() => useDocumentPersistence(props));

			let caught: unknown;
			await act(async () => {
				await result.current.autoSave.saveNow(true).catch((err: unknown) => {
					caught = err;
				});
			});

			expect(caught).toEqual(new Error("Save failed"));
			expect(props.resetChanges).not.toHaveBeenCalled();
			expect(loggerErrorMock).toHaveBeenCalledWith("Save failed:", expect.any(Error));
			expect(result.current.autoSave.saveState).toBe("error");
		});

		it("treats ERR_CONFLICT as a failed save", async () => {
			const onConflict = vi.fn();
			const props = baseProps({ onConflict });
			saveMock.mockRejectedValueOnce(new Error("ERR_CONFLICT: document was modified externally"));
			const { result } = renderHook(() => useDocumentPersistence(props));

			await act(async () => {
				await result.current.autoSave.saveNow();
			});

			expect(onConflict).toHaveBeenCalledTimes(1);
			expect(props.resetChanges).not.toHaveBeenCalled();
			expect(result.current.autoSave.saveState).not.toBe("saved");
			expect(loggerErrorMock).not.toHaveBeenCalledWith("Save failed:", expect.anything());
		});

		it("saves an existing document when no project is current", async () => {
			const props = baseProps({ currentProject: null, documentProjectAlias: "@notes" });
			const { result } = renderHook(() => useDocumentPersistence(props));

			await act(async () => {
				await result.current.autoSave.saveNow();
			});

			expect(saveMock).toHaveBeenCalledWith(expect.objectContaining({ projectAlias: "@notes" }));
			expect(props.resetChanges).toHaveBeenCalled();
		});

		it("fails a new document save when no project is current", async () => {
			const props = baseProps({
				currentProject: null,
				documentPath: undefined,
				documentProjectAlias: undefined,
				isEditMode: false,
				documentHash: null,
			});
			const { result } = renderHook(() => useDocumentPersistence(props));

			await act(async () => {
				await result.current.autoSave.saveNow();
			});

			expect(saveMock).not.toHaveBeenCalled();
			expect(props.resetChanges).not.toHaveBeenCalled();
			expect(result.current.autoSave.saveState).not.toBe("saved");
		});
	});

	describe("Project alias", () => {
		it("saves an existing document under its own project, not the current one", async () => {
			const props = baseProps({ documentProjectAlias: "@notes" });
			const { result } = renderHook(() => useDocumentPersistence(props));

			await act(async () => {
				await result.current.autoSave.saveNow();
			});

			expect(saveMock).toHaveBeenCalledWith(
				expect.objectContaining({ documentPath: "/test/doc", projectAlias: "@notes" }),
			);
		});

		it("keeps a new document in the project it was first saved to", async () => {
			const other: Project = { ...mockProject, id: "other-id", alias: "other-project" };
			saveMock.mockImplementation(async () => "projects/test-project/doc-new.json");
			const { result, rerender } = renderHook(
				({ currentProject }) =>
					useDocumentPersistence(
						baseProps({ documentPath: undefined, isEditMode: false, documentHash: null, currentProject }),
					),
				{ initialProps: { currentProject: mockProject } },
			);

			await act(async () => {
				await result.current.autoSave.saveNow();
			});
			rerender({ currentProject: other });
			await act(async () => {
				await result.current.autoSave.saveNow();
			});

			expect(saveMock).toHaveBeenCalledTimes(2);
			expect(saveMock).toHaveBeenLastCalledWith(
				expect.objectContaining({
					documentPath: "projects/test-project/doc-new.json",
					projectAlias: "test-project",
				}),
			);
		});
	});

	describe("Canvas compare key", () => {
		const scene = (count: number, bump?: number) => ({
			elements: Array.from({ length: count }, (_, i) => ({
				id: `el-${i}`,
				version: 1,
				versionNonce: i === bump ? 999_999 : 1000 + i,
			})),
			appState: {},
			files: {},
		});
		const canvasForm = (s: ReturnType<typeof scene>): Props["formData"] => ({
			...mockFormData,
			kind: "canvas",
			scene: s as unknown as Props["formData"]["scene"],
		});

		it("is a fixed-size digest that changes only when an element changes", () => {
			renderHook(() => useDocumentPersistence(baseProps({ formData: canvasForm(scene(3)) })));
			const small = compareKeys[compareKeys.length - 1];

			const { rerender } = renderHook(
				({ formData }) => useDocumentPersistence(baseProps({ formData })),
				{
					initialProps: { formData: canvasForm(scene(3000)) },
				},
			);
			const first = compareKeys[compareKeys.length - 1];
			expect(first.length - small.length).toBeLessThan(16);

			rerender({ formData: canvasForm(scene(3000)) });
			expect(compareKeys[compareKeys.length - 1]).toBe(first);

			rerender({ formData: canvasForm(scene(3000, 1500)) });
			expect(compareKeys[compareKeys.length - 1]).not.toBe(first);
		});
	});

	describe("Auto-save trigger", () => {
		it("should trigger auto-save when shouldAutoSave is true", async () => {
			const resetChanges = vi.fn();
			const onAutoSaveComplete = vi.fn();

			const { rerender } = renderHook(
				({ shouldAutoSave }) =>
					useDocumentPersistence(
						baseProps({
							documentPath: undefined,
							isEditMode: false,
							documentHash: null,
							shouldAutoSave,
							resetChanges,
							onAutoSaveComplete,
						}),
					),
				{ initialProps: { shouldAutoSave: false } },
			);

			rerender({ shouldAutoSave: true });

			await waitFor(() => {
				expect(onAutoSaveComplete).toHaveBeenCalled();
				expect(resetChanges).toHaveBeenCalled();
			});
		});
	});
});
