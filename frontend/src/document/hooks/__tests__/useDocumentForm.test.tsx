import { act, renderHook } from "@testing-library/react";
import { StrictMode } from "react";
import { describe, expect, it } from "vitest";
import { useDocumentForm } from "../useDocumentForm";

describe("useDocumentForm", () => {
	it("starts clean with default form data", () => {
		const { result } = renderHook(() => useDocumentForm());
		expect(result.current.hasChanges).toBe(false);
		expect(result.current.formData.title).toBe("");
	});

	it("marks dirty on a real title change", () => {
		const { result } = renderHook(() => useDocumentForm());
		act(() => {
			result.current.setTitle("Hello");
		});
		expect(result.current.hasChanges).toBe(true);
		expect(result.current.formData.title).toBe("Hello");
	});

	it("stays clean when a no-op update changes nothing", () => {
		const { result } = renderHook(() =>
			useDocumentForm({ title: "Keep", blocks: [], tags: ["a"], kind: "document" }),
		);
		act(() => {
			result.current.setTitle("Keep");
		});
		expect(result.current.hasChanges).toBe(false);
	});

	it("stays clean when setTags receives the same tags reordered", () => {
		const { result } = renderHook(() =>
			useDocumentForm({ title: "T", blocks: [], tags: ["a", "b"], kind: "document" }),
		);
		act(() => {
			result.current.setTags(["b", "a"]);
		});
		expect(result.current.hasChanges).toBe(false);
	});

	it("chains consecutive updates within one act", () => {
		const { result } = renderHook(() => useDocumentForm());
		act(() => {
			result.current.setTitle("A");
			result.current.setTitle("AB");
		});
		expect(result.current.formData.title).toBe("AB");
		expect(result.current.hasChanges).toBe(true);
	});

	it("initializeForm resets dirtiness and accepts later edits", () => {
		const { result } = renderHook(() => useDocumentForm());
		act(() => {
			result.current.setTitle("draft");
		});
		expect(result.current.hasChanges).toBe(true);

		act(() => {
			result.current.initializeForm({
				title: "Loaded",
				blocks: [],
				tags: [],
				kind: "document",
			});
		});
		expect(result.current.hasChanges).toBe(false);
		expect(result.current.formData.title).toBe("Loaded");

		act(() => {
			result.current.setTitle("Loaded!");
		});
		expect(result.current.hasChanges).toBe(true);
	});

	it("resetChanges clears dirtiness without touching data", () => {
		const { result } = renderHook(() => useDocumentForm());
		act(() => {
			result.current.setTitle("x");
		});
		act(() => {
			result.current.resetChanges(result.current.formData);
		});
		expect(result.current.hasChanges).toBe(false);
		expect(result.current.formData.title).toBe("x");
	});

	it("resetChanges with a stale snapshot keeps edits made during the save dirty", () => {
		const { result } = renderHook(() => useDocumentForm());
		act(() => {
			result.current.setTitle("a");
		});
		const saved = result.current.formData;
		act(() => {
			result.current.setTitle("ab");
		});
		act(() => {
			result.current.resetChanges(saved);
		});
		expect(result.current.hasChanges).toBe(true);

		act(() => {
			result.current.resetChanges(result.current.formData);
		});
		expect(result.current.hasChanges).toBe(false);
	});

	it("behaves under StrictMode double invocation", () => {
		const { result } = renderHook(() => useDocumentForm(), {
			wrapper: ({ children }) => <StrictMode>{children}</StrictMode>,
		});
		act(() => {
			result.current.setTitle("strict");
		});
		expect(result.current.formData.title).toBe("strict");
		expect(result.current.hasChanges).toBe(true);
	});
});
