import { render } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { renderSnippet } from "../renderSnippet";

describe("renderSnippet", () => {
	it("keeps comparison operators and highlights the match", () => {
		const { container } = render(renderSnippet("if a < b and <mark>c</mark> > d"));
		expect(container.textContent).toBe("if a < b and c > d");
		const marks = container.querySelectorAll("mark");
		expect(marks).toHaveLength(1);
		expect(marks[0].textContent).toBe("c");
	});

	it("keeps generic type parameters", () => {
		const { container } = render(renderSnippet("use Vec<String> for <mark>names</mark>"));
		expect(container.textContent).toContain("Vec<String>");
	});

	it("does not decode HTML entities", () => {
		const { container } = render(renderSnippet("&lt;b&gt;"));
		expect(container.textContent).toBe("&lt;b&gt;");
	});

	it("renders injected markup as text", () => {
		const { container } = render(
			renderSnippet('<img src=x onerror=alert(1)> <mark onclick="x">y</mark>'),
		);
		expect(container.querySelector("img")).toBeNull();
		expect(container.querySelector("[onclick]")).toBeNull();
		expect(container.textContent).toContain("<img");
	});
});
