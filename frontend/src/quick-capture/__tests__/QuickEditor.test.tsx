import { fireEvent, render, screen } from "@testing-library/react";
import { useState } from "react";
import { describe, expect, it, vi } from "vitest";
import { QuickEditor } from "../QuickEditor";

const ACCESSIBILITY_PROJECTS = [
	{ id: "1", alias: "work", name: "Work" },
	{ id: "2", alias: "web", name: "Web" },
];

const StatefulQuickEditor = () => {
	const [value, setValue] = useState("");
	return <QuickEditor value={value} onChange={setValue} projects={ACCESSIBILITY_PROJECTS} />;
};

describe("QuickEditor", () => {
	it("exposes the @project list as a listbox tied to the textbox", () => {
		render(<StatefulQuickEditor />);

		const textbox = screen.getByRole("textbox", { name: "Quick capture note" });
		fireEvent.change(textbox, { target: { value: "@w" } });

		const listbox = screen.getByRole("listbox");
		const options = screen.getAllByRole("option");
		expect(textbox).toHaveAttribute("aria-controls", listbox.id);
		expect(textbox).toHaveAttribute("aria-activedescendant", options[0].id);

		fireEvent.keyDown(textbox, { key: "ArrowDown" });

		expect(textbox).toHaveAttribute("aria-activedescendant", options[1].id);
	});

	it("renders textarea with placeholder", () => {
		render(<QuickEditor value="" onChange={vi.fn()} />);

		const textarea = screen.getByPlaceholderText("What's on your mind?");
		expect(textarea).toBeInTheDocument();
	});

	it("calls onChange when typing", () => {
		const onChange = vi.fn();
		render(<QuickEditor value="" onChange={onChange} />);

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Hello" } });

		expect(onChange).toHaveBeenCalledWith("Hello");
	});

	it("highlights #tags in green", () => {
		render(<QuickEditor value="Fix bug #urgent" onChange={vi.fn()} />);

		// The highlight layer should contain a span with the tag
		const highlightLayer = document.querySelector("[data-testid='highlight-layer']");
		expect(highlightLayer).toBeInTheDocument();
		expect(highlightLayer?.innerHTML).toContain("#urgent");
		expect(highlightLayer?.innerHTML).toContain("qc-token-tag");
	});

	it("highlights @project in blue", () => {
		render(<QuickEditor value="Note @work" onChange={vi.fn()} />);

		const highlightLayer = document.querySelector("[data-testid='highlight-layer']");
		expect(highlightLayer).toBeInTheDocument();
		expect(highlightLayer?.innerHTML).toContain("@work");
		expect(highlightLayer?.innerHTML).toContain("qc-token-project");
	});

	it("respects maxLength", () => {
		render(<QuickEditor value="" onChange={vi.fn()} maxLength={100} />);

		const textarea = screen.getByRole("textbox");
		expect(textarea).toHaveAttribute("maxLength", "100");
	});

	it("auto-focuses on mount when autoFocus is true", () => {
		render(<QuickEditor value="" onChange={vi.fn()} autoFocus />);

		const textarea = screen.getByRole("textbox");
		expect(document.activeElement).toBe(textarea);
	});

	it("displays current value", () => {
		render(<QuickEditor value="Existing content" onChange={vi.fn()} />);

		const textarea = screen.getByRole("textbox");
		expect(textarea).toHaveValue("Existing content");
	});

	it("calls onKeyDown when key is pressed", () => {
		const onKeyDown = vi.fn();
		render(<QuickEditor value="" onChange={vi.fn()} onKeyDown={onKeyDown} />);

		const textarea = screen.getByRole("textbox");
		fireEvent.keyDown(textarea, { key: "Enter" });

		expect(onKeyDown).toHaveBeenCalled();
	});

	it("shows character count when near limit", () => {
		const longText = "a".repeat(8500);
		render(<QuickEditor value={longText} onChange={vi.fn()} maxLength={10000} />);

		expect(screen.getByText(/8500/)).toBeInTheDocument();
	});

	it("shows character count in red when very close to limit", () => {
		const longText = "a".repeat(9600);
		render(<QuickEditor value={longText} onChange={vi.fn()} maxLength={10000} />);

		const counter = screen.getByTestId("char-counter");
		expect(counter).toHaveClass("text-red");
	});
});
