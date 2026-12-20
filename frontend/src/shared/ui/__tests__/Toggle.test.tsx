import { render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { Toggle } from "../Toggle";

describe("Toggle", () => {
	it("exposes its label as the switch's accessible name", () => {
		render(<Toggle label="Enable Git Sync" checked={false} onChange={vi.fn()} />);

		expect(screen.getByRole("switch", { name: "Enable Git Sync" })).toBeInTheDocument();
	});
});
