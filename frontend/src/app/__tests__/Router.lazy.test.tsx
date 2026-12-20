import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Router } from "../Router";

const evaluated = vi.hoisted(() => ({ value: false }));

vi.mock("../../pane/components/PaneLayoutView", () => {
	evaluated.value = true;
	return { PaneLayoutView: () => <div>pane-layout</div> };
});

vi.mock("../../dashboard", () => ({ Dashboard: () => null }));

describe("Router", () => {
	it("loads the pane layout only when a document is opened", async () => {
		const { rerender } = render(<Router currentPage="dashboard" />);
		expect(evaluated.value).toBe(false);

		rerender(<Router currentPage="document" />);
		expect(await screen.findByText("pane-layout")).toBeInTheDocument();
		expect(evaluated.value).toBe(true);
	});
});
