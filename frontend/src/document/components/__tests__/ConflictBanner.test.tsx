import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { ConflictBanner } from "../ConflictBanner";

describe("ConflictBanner", () => {
	it("announces the conflict and the paused autosave with real theme tokens", () => {
		render(<ConflictBanner onKeepMine={vi.fn()} onReloadFromDisk={vi.fn()} />);

		const alert = screen.getByRole("alert");
		expect(alert).toHaveTextContent("External Change");
		expect(alert).toHaveTextContent("Autosave is paused");
		expect(alert.className).toContain("text-yellow");
		expect(alert.className).not.toContain("warning");
		expect(alert.querySelector("svg")).toHaveAttribute("aria-hidden", "true");
	});

	it("offers only Recreate when the file was deleted outside the app", () => {
		const onRecreate = vi.fn();
		render(
			<ConflictBanner
				deleted
				onRecreate={onRecreate}
				onKeepMine={vi.fn()}
				onReloadFromDisk={vi.fn()}
			/>,
		);

		expect(screen.getByRole("alert")).toHaveTextContent("This document was deleted outside the app.");
		expect(screen.queryByRole("button", { name: "Keep Mine" })).toBeNull();
		expect(screen.queryByRole("button", { name: "Reload" })).toBeNull();
		fireEvent.click(screen.getByRole("button", { name: "Recreate" }));
		expect(onRecreate).toHaveBeenCalledTimes(1);
	});
});
