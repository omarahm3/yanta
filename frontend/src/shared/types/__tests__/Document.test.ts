import { describe, expect, it } from "vitest";
import type * as documentModels from "../../../../bindings/yanta/internal/document/models";
import { documentFromModel, documentToSaveRequest, documentWithTagsFromModel } from "../Document";

function model(overrides: Partial<documentModels.Document> = {}): documentModels.Document {
	return {
		path: "projects/@p/doc-p-1.json",
		project_alias: "@p",
		title: "Title",
		kind: "document",
		mtime_ns: 0,
		size_bytes: 0,
		has_code: false,
		has_images: false,
		has_links: false,
		created_at: "2026-12-20 13:33:29.123",
		updated_at: "2026-12-20T13:33:29Z",
		deleted_at: "",
		tags: [],
		...overrides,
	};
}

describe("documentFromModel", () => {
	it.each([
		["SQLite default", "2026-12-20 13:33:29.123"],
		["RFC3339", "2026-12-20T13:33:29Z"],
	])("parses %s timestamps", (_label, value) => {
		const doc = documentFromModel(model({ created_at: value, updated_at: value }));
		expect(Number.isNaN(doc.created.getTime())).toBe(false);
		expect(Number.isNaN(doc.updated.getTime())).toBe(false);
	});

	it.each<[string, Partial<documentModels.Document>]>([
		["empty created_at", { created_at: "" }],
		["garbage updated_at", { updated_at: "garbage" }],
		["unknown kind", { kind: "weird" }],
		["empty kind", { kind: "" }],
	])("throws on %s", (_label, overrides) => {
		expect(() => documentFromModel(model(overrides))).toThrow();
	});

	it("keeps canvas kind", () => {
		expect(documentFromModel(model({ kind: "canvas" })).kind).toBe("canvas");
	});
});

describe("documentWithTagsFromModel", () => {
	it("round-trips blocks, tags and kind into a save request", () => {
		const blocks = [{ id: "b1", type: "paragraph", content: [], children: [] }];
		const withTags = {
			...model({ tags: ["a"] }),
			File: { blocks, kind: "document" },
			Tags: ["a"],
		} as unknown as documentModels.DocumentWithTags;

		const request = documentToSaveRequest(documentWithTagsFromModel(withTags));

		expect(request.blocks).toEqual(blocks);
		expect(request.tags).toEqual(["a"]);
		expect(request.kind).toBe("document");
	});

	it("throws on an invalid updated_at", () => {
		const withTags = {
			...model({ updated_at: "garbage" }),
			File: null,
			Tags: [],
		} as unknown as documentModels.DocumentWithTags;

		expect(() => documentWithTagsFromModel(withTags)).toThrow();
	});
});
