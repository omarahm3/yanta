import { act, render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useDialogStore } from "../../stores/dialog.store";
import { useErrorDialogStore } from "../../stores/errorDialog.store";
import type { ParsedGitError } from "../../utils/gitErrorParser";
import { GlobalErrorDialog } from "../GlobalErrorDialog";

const makeError = (title: string, suggestions: string[] = []): ParsedGitError => ({
	type: "NETWORK",
	title,
	message: `${title} message`,
	technicalDetails: `${title} details`,
	suggestions,
});

const footerClose = () => screen.getAllByRole("button", { name: "Close" })[1];

describe("GlobalErrorDialog", () => {
	beforeEach(() => {
		useErrorDialogStore.getState().reset();
		useDialogStore.getState().reset();
	});

	it("holds the dialog count while an error is shown so global hotkeys stay suppressed", async () => {
		const user = userEvent.setup();
		render(<GlobalErrorDialog />);
		expect(useDialogStore.getState().openCount).toBe(0);

		act(() => useErrorDialogStore.setState({ queue: [makeError("First")] }));
		expect(useDialogStore.getState().openCount).toBe(1);

		await user.click(footerClose());
		expect(useDialogStore.getState().openCount).toBe(0);
	});

	it("shows errors in queue order and advances on Close and Escape", async () => {
		const user = userEvent.setup();
		useErrorDialogStore.setState({ queue: [makeError("First"), makeError("Second")] });
		render(<GlobalErrorDialog />);

		expect(screen.getByRole("heading", { name: "First" })).toBeInTheDocument();

		await user.click(footerClose());
		expect(screen.getByRole("heading", { name: "Second" })).toBeInTheDocument();
		expect(useDialogStore.getState().openCount).toBe(1);

		await user.keyboard("{Escape}");
		expect(screen.queryByRole("dialog")).not.toBeInTheDocument();
		expect(useErrorDialogStore.getState().queue).toHaveLength(0);
		expect(useDialogStore.getState().openCount).toBe(0);
	});

	it("renders duplicate suggestions without a React key warning", () => {
		const consoleError = vi.spyOn(console, "error").mockImplementation(() => {});
		useErrorDialogStore.setState({ queue: [makeError("Dup", ["Retry", "Retry"])] });
		render(<GlobalErrorDialog />);

		expect(screen.getAllByText("Retry")).toHaveLength(2);
		const keyWarnings = consoleError.mock.calls.filter((args) =>
			args.some((arg) => typeof arg === "string" && arg.includes("same key")),
		);
		expect(keyWarnings).toHaveLength(0);
		consoleError.mockRestore();
	});
});
