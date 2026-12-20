import { describe, expect, it } from "vitest";
import type { BlockNoteBlock } from "../../../shared/types/Document";
import { extractTitleFromBlocks } from "../documentUtils";

const h1 = (text: string): BlockNoteBlock[] => [
	{
		id: "h",
		type: "heading",
		props: { level: 1 },
		content: [{ type: "text", text, styles: {} }],
		children: [],
	},
];

const utf8Bytes = (s: string) => new TextEncoder().encode(s).length;

describe("extractTitleFromBlocks", () => {
	it("collapses a hard break in the H1 into one space", () => {
		expect(extractTitleFromBlocks(h1("a\nb"))).toBe("a b");
		expect(extractTitleFromBlocks(h1("a \r\n\n b"))).toBe("a b");
	});

	it("keeps a long CJK title within the backend's 512-byte limit", () => {
		const title = extractTitleFromBlocks(h1("漢".repeat(180)));
		expect(utf8Bytes(title)).toBeLessThanOrEqual(512);
		expect(title.endsWith("...")).toBe(true);
		expect(title).not.toMatch(/[\r\n]/);
	});

	it("truncates by code point, never splitting a surrogate pair", () => {
		const title = extractTitleFromBlocks(h1("😀".repeat(250)));
		expect(title).toBe(`${"😀".repeat(127)}...`);
	});

	it("caps ASCII titles at 200 characters", () => {
		expect(extractTitleFromBlocks(h1("a".repeat(250)))).toBe(`${"a".repeat(200)}...`);
		expect(extractTitleFromBlocks(h1("a".repeat(200)))).toBe("a".repeat(200));
	});

	it("returns Untitled for a whitespace-only H1", () => {
		expect(extractTitleFromBlocks(h1(" \n ")).valueOf()).toBe("Untitled");
	});
});
