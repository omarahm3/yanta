import { act, fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useSaveErrorStore } from "../../../shared/stores/saveError.store";
import { SaveErrorBanner } from "../SaveErrorBanner";

describe("SaveErrorBanner", () => {
	beforeEach(() => {
		useSaveErrorStore.setState({ errors: new Map(), hasDirtyError: false });
	});

	const showError = () => {
		act(() => {
			useSaveErrorStore.getState().setError({}, new Error("disk full"), vi.fn());
		});
	};

	it("clears the error when the Close (X) button is clicked", () => {
		render(<SaveErrorBanner />);
		showError();

		fireEvent.click(screen.getByRole("button", { name: "Close" }));

		expect(screen.queryByText("Save failed")).toBeNull();
		expect(useSaveErrorStore.getState().errors.size).toBe(0);
	});

	it("announces the failure as an alert without moving focus", () => {
		const editor = document.createElement("input");
		document.body.appendChild(editor);
		editor.focus();

		render(<SaveErrorBanner />);
		showError();

		expect(screen.getByRole("alert")).toHaveTextContent("Save failed");
		expect(document.activeElement).toBe(editor);
		editor.remove();
	});
});
