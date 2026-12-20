import type { BlockNoteBlock } from "../../shared/types/Document";

const TITLE_MAX_CODE_POINTS = 200;
// Backend validateTitle caps titles at 512 bytes; leave room for the "..." suffix.
const TITLE_MAX_BYTES = 512 - 3;
const utf8 = new TextEncoder();

export const extractTitleFromBlocks = (blocks: BlockNoteBlock[]): string => {
	if (!blocks || blocks.length === 0) return "Untitled";

	const firstBlock = blocks[0];
	if (firstBlock.type !== "heading" || firstBlock.props?.level !== 1) {
		return "Untitled";
	}

	const text = firstBlock.content
		?.map((c) => c.text || "")
		.join("")
		.replace(/\s*[\r\n]+\s*/g, " ")
		.trim();

	if (!text) return "Untitled";

	let out = "";
	let count = 0;
	let bytes = 0;
	for (const ch of text) {
		const n = utf8.encode(ch).length;
		if (count === TITLE_MAX_CODE_POINTS || bytes + n > TITLE_MAX_BYTES) {
			return `${out}...`;
		}
		out += ch;
		count++;
		bytes += n;
	}
	return text;
};
