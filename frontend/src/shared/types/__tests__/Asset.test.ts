import { describe, expect, it } from "vitest";
import { nativeFileDropFromEvent } from "../Asset";

describe("nativeFileDropFromEvent", () => {
	it("parses a well-formed drop payload", () => {
		const payload = {
			x: 10,
			y: 20,
			files: [{ name: "a.png", mime: "image/png", dataURL: "data:image/png;base64,AAAA" }],
		};
		expect(nativeFileDropFromEvent(payload)).toEqual(payload);
	});

	it.each([
		["null", null],
		["missing coordinates", { files: [] }],
		["files not an array", { x: 1, y: 2, files: {} }],
		["file missing dataURL", { x: 1, y: 2, files: [{ name: "a.png", mime: "image/png" }] }],
	])("throws on %s", (_label, payload) => {
		expect(() => nativeFileDropFromEvent(payload)).toThrow();
	});
});
