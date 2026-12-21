import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { UpdateBanner } from "../UpdateBanner";

const dismiss = vi.fn();

vi.mock("../../../shared/hooks/useUpdateCheck", () => ({
	useUpdateCheck: () => ({
		updateInfo: { latestVersion: "9.9.9", currentVersion: "1.0.0", releaseUrl: "x" },
		showPrompt: true,
		dismiss,
	}),
}));

describe("UpdateBanner", () => {
	beforeEach(() => {
		dismiss.mockClear();
	});

	it("ignores a global Escape press", () => {
		render(<UpdateBanner />);
		fireEvent.keyDown(window, { key: "Escape" });
		expect(dismiss).not.toHaveBeenCalled();
		expect(screen.getByText("Update available")).toBeInTheDocument();
	});

	it("dismisses from the Later button", () => {
		render(<UpdateBanner />);
		fireEvent.click(screen.getByRole("button", { name: "Later" }));
		expect(dismiss).toHaveBeenCalledTimes(1);
	});
});
