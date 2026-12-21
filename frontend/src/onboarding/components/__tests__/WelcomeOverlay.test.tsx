import { act, fireEvent, render, screen } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { useDialogStore } from "../../../shared/stores/dialog.store";
import { useOnboardingStore } from "../../../shared/stores/onboarding.store";
import { WelcomeOverlay } from "../WelcomeOverlay";

const STORAGE_KEY = "yanta_onboarding";

describe("WelcomeOverlay", () => {
	beforeEach(() => {
		localStorage.clear();
		useOnboardingStore.setState({ onboardingData: null });
		useDialogStore.getState().reset();
		vi.useFakeTimers();
	});

	afterEach(() => {
		vi.clearAllTimers();
		vi.useRealTimers();
	});

	describe("visibility", () => {
		it("does not render when onboarding is complete", () => {
			useOnboardingStore.setState({
				onboardingData: {
					completedWelcome: true,
					completedAt: 1000,
					version: "1.0.0",
				},
			});

			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			expect(screen.queryByTestId("welcome-overlay")).not.toBeInTheDocument();
		});

		it("does not render initially before delay", () => {
			render(<WelcomeOverlay />);

			expect(screen.queryByTestId("welcome-overlay")).not.toBeInTheDocument();
		});

		it("renders after 500ms delay when onboarding not complete", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			expect(screen.getByTestId("welcome-overlay")).toBeInTheDocument();
		});
	});

	describe("content", () => {
		it("displays the welcome title", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			expect(screen.getByText("Welcome to YANTA")).toBeInTheDocument();
		});

		it("displays the tagline", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			expect(screen.getByText("Your keyboard-first note-taking companion")).toBeInTheDocument();
		});

		it("displays Ctrl+K shortcut for command palette", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			expect(screen.getByText("Ctrl")).toBeInTheDocument();
			expect(screen.getByText("K")).toBeInTheDocument();
			expect(screen.getByText("Open Command Palette")).toBeInTheDocument();
		});

		it("displays ? shortcut for help", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			expect(screen.getByText("?")).toBeInTheDocument();
			expect(screen.getByText("View All Shortcuts")).toBeInTheDocument();
		});

		it("displays tip about command palette shortcuts", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			expect(
				screen.getByText("The command palette shows keyboard shortcuts for each action."),
			).toBeInTheDocument();
		});

		it("displays the dismiss button", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			expect(screen.getByText("Got it, let's start")).toBeInTheDocument();
		});
	});

	describe("accessibility", () => {
		it("has correct aria attributes", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			const dialog = screen.getByRole("dialog", { name: "Welcome to YANTA" });
			expect(dialog).toHaveAccessibleDescription("Your keyboard-first note-taking companion");
		});

		it("focuses the dismiss button when overlay appears", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			const button = screen.getByTestId("welcome-dismiss-button");
			expect(document.activeElement).toBe(button);
		});
	});

	describe("dismissal", () => {
		it("dismisses when clicking the button", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			expect(screen.getByTestId("welcome-overlay")).toBeInTheDocument();

			fireEvent.click(screen.getByTestId("welcome-dismiss-button"));

			expect(screen.queryByTestId("welcome-overlay")).not.toBeInTheDocument();
		});

		it("does not dismiss on Enter targeted outside the card", () => {
			render(
				<>
					<button type="button">outside</button>
					<WelcomeOverlay />
				</>,
			);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			fireEvent.keyDown(screen.getByText("outside"), { key: "Enter" });

			expect(screen.getByTestId("welcome-overlay")).toBeInTheDocument();
		});

		it("registers exactly one open dialog while shown", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			expect(useDialogStore.getState().openCount).toBe(1);

			fireEvent.click(screen.getByTestId("welcome-dismiss-button"));

			expect(useDialogStore.getState().openCount).toBe(0);
		});

		it("dismisses when pressing Escape", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			expect(screen.getByTestId("welcome-overlay")).toBeInTheDocument();

			fireEvent.keyDown(document.activeElement ?? document.body, { key: "Escape" });

			expect(screen.queryByTestId("welcome-overlay")).not.toBeInTheDocument();
		});

		it("marks onboarding as complete on dismiss", () => {
			vi.setSystemTime(new Date(5000));
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			fireEvent.click(screen.getByTestId("welcome-dismiss-button"));

			const stored = JSON.parse(localStorage.getItem(STORAGE_KEY) || "{}");
			expect(stored.completedWelcome).toBe(true);
			expect(stored.completedAt).toBe(5500); // 5000 + 500ms delay
		});

		it("does not dismiss when clicking the backdrop", () => {
			render(<WelcomeOverlay />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			const backdrop = document.querySelector('[data-slot="dialog-overlay"]');
			if (!backdrop) throw new Error("dialog overlay not rendered");
			fireEvent.pointerDown(backdrop);
			fireEvent.click(backdrop);

			expect(screen.getByTestId("welcome-overlay")).toBeInTheDocument();
		});
	});

	describe("styling", () => {
		it("applies custom className", () => {
			render(<WelcomeOverlay className="custom-class" />);

			act(() => {
				vi.advanceTimersByTime(500);
			});

			const overlay = screen.getByTestId("welcome-overlay");
			expect(overlay).toHaveClass("custom-class");
		});
	});
});
