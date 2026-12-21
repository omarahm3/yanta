import { fireEvent, render, screen } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useDialogStore } from "../../stores/dialog.store";
import { HotkeyInput } from "../HotkeyInput";

const renderInput = (props: Partial<React.ComponentProps<typeof HotkeyInput>> = {}) =>
	render(<HotkeyInput label="Save" value="" onChange={() => {}} {...props} />);

describe("HotkeyInput", () => {
	beforeEach(() => {
		useDialogStore.getState().reset();
	});

	it("holds the dialog lock only while capturing", () => {
		const { unmount } = renderInput();
		const el = screen.getByRole("button");
		expect(useDialogStore.getState().openCount).toBe(0);

		fireEvent.click(el);
		expect(useDialogStore.getState().openCount).toBe(1);

		fireEvent.keyDown(el, { key: "Escape" });
		expect(useDialogStore.getState().openCount).toBe(0);

		fireEvent.click(el);
		expect(useDialogStore.getState().openCount).toBe(1);
		unmount();
		expect(useDialogStore.getState().openCount).toBe(0);
	});

	it("renders with placeholder when no value", () => {
		renderInput();
		expect(screen.getByText("Click and press keys...")).toBeInTheDocument();
	});

	it("renders the committed value", () => {
		renderInput({ value: "Ctrl+S" });
		expect(screen.getByText("Ctrl+S")).toBeInTheDocument();
	});

	it("exposes a named button", () => {
		renderInput({ value: "Ctrl+S" });
		expect(screen.getByRole("button", { name: /Shortcut for Save/ })).toBeInTheDocument();
	});

	it("commits a key combo immediately on capture", () => {
		const onChange = vi.fn();
		renderInput({ onChange });

		const el = screen.getByRole("button");
		fireEvent.click(el);
		fireEvent.keyDown(el, { key: "s", ctrlKey: true });

		expect(onChange).toHaveBeenCalledWith("Ctrl+S");
	});

	it("ignores modifier-only key presses", () => {
		const onChange = vi.fn();
		renderInput({ onChange });

		const el = screen.getByRole("button");
		fireEvent.click(el);
		fireEvent.keyDown(el, { key: "Control", ctrlKey: true });

		expect(onChange).not.toHaveBeenCalled();
	});

	it("Esc cancels capture without committing", () => {
		const onChange = vi.fn();
		renderInput({ onChange });

		const el = screen.getByRole("button");
		fireEvent.click(el);
		fireEvent.keyDown(el, { key: "Escape" });

		expect(onChange).not.toHaveBeenCalled();
		expect(screen.queryByText("Press keys...")).not.toBeInTheDocument();
	});

	it("does not call onChange on blur when nothing was captured", () => {
		const onChange = vi.fn();
		renderInput({ onChange });

		const el = screen.getByRole("button");
		fireEvent.click(el);
		fireEvent.blur(el);

		expect(onChange).not.toHaveBeenCalled();
	});

	it("respects disabled prop", () => {
		const onChange = vi.fn();
		renderInput({ onChange, disabled: true });

		const el = screen.getByRole("button");
		fireEvent.click(el);
		fireEvent.keyDown(el, { key: "s", ctrlKey: true });

		expect(onChange).not.toHaveBeenCalled();
	});

	it("does not start capturing on focus alone", () => {
		renderInput();
		fireEvent.focus(screen.getByRole("button"));
		expect(screen.queryByText("Press keys...")).not.toBeInTheDocument();
	});

	it("lets Tab and Shift+Tab move focus without recording them", () => {
		const onChange = vi.fn();
		renderInput({ onChange });

		const el = screen.getByRole("button");
		fireEvent.focus(el);
		expect(fireEvent.keyDown(el, { key: "Tab" })).toBe(true);
		expect(fireEvent.keyDown(el, { key: "Tab", shiftKey: true })).toBe(true);

		fireEvent.click(el);
		expect(fireEvent.keyDown(el, { key: "Tab" })).toBe(true);

		expect(onChange).not.toHaveBeenCalled();
	});

	it("starts capturing on Enter or Space while focused", () => {
		const onChange = vi.fn();
		renderInput({ onChange });

		const el = screen.getByRole("button");
		fireEvent.focus(el);
		fireEvent.keyDown(el, { key: "Enter" });
		expect(screen.getByText("Press keys...")).toBeInTheDocument();
		expect(onChange).not.toHaveBeenCalled();

		fireEvent.keyDown(el, { key: "Escape" });
		fireEvent.keyDown(el, { key: " " });
		expect(screen.getByText("Press keys...")).toBeInTheDocument();
		expect(onChange).not.toHaveBeenCalled();
	});
});
