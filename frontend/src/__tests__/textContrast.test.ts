import { readdirSync, readFileSync } from "node:fs";
import { resolve, sep } from "node:path";
import { describe, expect, it } from "vitest";

const srcDir = resolve(__dirname, "..");
const DIMMED_TEXT = /text-text-dim\/\d+/;

describe("text contrast", () => {
	it("never dims text-text-dim with an opacity modifier outside disabled controls", () => {
		const offenders = readdirSync(srcDir, { recursive: true, encoding: "utf8" })
			.filter((file) => file.endsWith(".tsx") && !file.split(sep).includes("__tests__"))
			.flatMap((file) =>
				readFileSync(resolve(srcDir, file), "utf8")
					.split("\n")
					.map((line, index) => ({ line, location: `${file}:${index + 1}` }))
					.filter(({ line }) => DIMMED_TEXT.test(line) && !line.includes("cursor-not-allowed"))
					.map(({ location }) => location),
			);

		expect(offenders).toEqual([]);
	});
});
