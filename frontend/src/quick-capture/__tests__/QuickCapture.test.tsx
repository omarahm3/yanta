import { act, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { DialogProvider } from "../../app/context";
import { HotkeyProvider } from "../../hotkeys";
import { UserProgressProvider } from "../../onboarding";
import { QuickCapture } from "../QuickCapture";

const renderQuickCapture = () =>
	render(
		<DialogProvider>
			<HotkeyProvider>
				<UserProgressProvider>
					<QuickCapture />
				</UserProgressProvider>
			</HotkeyProvider>
		</DialogProvider>,
	);

// Create mock function before vi.mock hoisting
const mockClose = vi.fn();

// Mock projects – use this list so tests set "last project" from actual mock data
const MOCK_PROJECTS = [
	{ id: "1", alias: "personal", name: "Personal" },
	{ id: "2", alias: "work", name: "Work" },
];

// Mock useNotification with stable references (avoid infinite re-render loops)
const mockNotify = {
	success: vi.fn(),
	error: vi.fn(),
	info: vi.fn(),
	warning: vi.fn(),
};
vi.mock("../../shared/hooks", () => ({
	useNotification: () => mockNotify,
}));

// Mock the journal service
vi.mock("../../../bindings/yanta/internal/journal/wailsservice", () => ({
	AppendEntry: vi.fn(() => Promise.resolve({ id: "abc123", content: "Test" })),
	DeleteEntry: vi.fn(() => Promise.resolve()),
}));

// Mock the project service
vi.mock("../../../bindings/yanta/internal/project/service", () => ({
	ListActive: vi.fn(() => Promise.resolve(MOCK_PROJECTS)),
}));

// Mock the system service (ShowWindow is called by the "Open" action)
vi.mock("../../../bindings/yanta/internal/system/service", () => ({
	ShowWindow: vi.fn(() => Promise.resolve()),
}));

// Mock window close - use module-level mock
vi.mock("@wailsio/runtime", () => ({
	Call: {
		ByID: vi.fn(() => Promise.resolve({})),
		ByName: vi.fn(() => Promise.resolve({})),
	},
	CancellablePromise: Promise,
	Create: {
		Any: (x: unknown) => x,
		Array: () => (arr: unknown) => arr,
		Map: () => (obj: unknown) => obj,
		Nullable: () => (val: unknown) => val,
		Struct: () => (x: unknown) => x,
	},
	Events: {
		On: vi.fn(() => () => {}),
		Emit: vi.fn(),
		Off: vi.fn(),
	},
	Browser: {
		OpenURL: vi.fn(() => Promise.resolve()),
	},
	System: {
		IsMac: vi.fn(() => false),
		IsWindows: vi.fn(() => true),
		IsLinux: vi.fn(() => false),
	},
	Window: {
		Close: () => mockClose(),
	},
}));

describe("QuickCapture", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		localStorage.clear();
	});

	afterEach(() => {
		vi.useRealTimers();
	});

	it("renders all components", async () => {
		renderQuickCapture();

		// Wait for projects to load
		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		// Footer hints - use getAllByText since there are multiple "Save" elements
		expect(screen.getAllByText(/Save/).length).toBeGreaterThan(0);
		expect(screen.getByText(/Cancel/)).toBeInTheDocument();
	});

	it("saves on Ctrl+Enter", async () => {
		const { AppendEntry } = await import("../../../bindings/yanta/internal/journal/wailsservice");

		// Use a project from the mock list so we don't assume a hardcoded project exists
		localStorage.setItem("yanta:lastProject:test", MOCK_PROJECTS[0].alias);
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Test note" } });
		fireEvent.keyDown(textarea, { key: "Enter", ctrlKey: true });

		await waitFor(() => {
			expect(AppendEntry).toHaveBeenCalled();
		});
	});

	it("closes on Escape when empty", async () => {
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.keyDown(textarea, { key: "Escape" });

		expect(mockClose).toHaveBeenCalled();
	});

	it("shows hint on first Escape with text", async () => {
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Some text" } });
		fireEvent.keyDown(textarea, { key: "Escape" });

		// Should show hint, not close
		expect(mockClose).not.toHaveBeenCalled();
		expect(screen.getByText(/Press Esc again to discard/)).toBeInTheDocument();
	});

	it("closes on double Escape with text", async () => {
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Some text" } });

		// First Escape - shows hint
		fireEvent.keyDown(textarea, { key: "Escape" });
		expect(mockClose).not.toHaveBeenCalled();

		// Second Escape - closes
		fireEvent.keyDown(textarea, { key: "Escape" });
		expect(mockClose).toHaveBeenCalled();
	});

	it("saves and clears on Shift+Enter", async () => {
		const { AppendEntry } = await import("../../../bindings/yanta/internal/journal/wailsservice");

		// Use a project from the mock list so we don't assume a hardcoded project exists
		localStorage.setItem("yanta:lastProject:test", MOCK_PROJECTS[0].alias);
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "First note" } });
		fireEvent.keyDown(textarea, { key: "Enter", shiftKey: true });

		await waitFor(() => {
			expect(AppendEntry).toHaveBeenCalled();
		});

		// Should clear but not close (ready for another note)
		expect(mockClose).not.toHaveBeenCalled();

		await waitFor(() => {
			expect(textarea).toHaveValue("");
		});
	});

	it("displays extracted tags as chips", async () => {
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Fix bug #urgent #backend" } });

		await waitFor(() => {
			expect(screen.getByText("urgent")).toBeInTheDocument();
			expect(screen.getByText("backend")).toBeInTheDocument();
		});
	});

	it("shows project list when typing @ and filters as user types", async () => {
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox") as HTMLTextAreaElement;
		fireEvent.change(textarea, { target: { value: "@" } });
		textarea.setSelectionRange(1, 1);
		fireEvent.select(textarea);

		await waitFor(() => {
			expect(screen.getByTestId("project-list")).toBeInTheDocument();
			expect(screen.getByText("@personal")).toBeInTheDocument();
			expect(screen.getByText("@work")).toBeInTheDocument();
		});

		fireEvent.change(textarea, { target: { value: "@wo" } });
		textarea.setSelectionRange(3, 3);
		fireEvent.select(textarea);

		await waitFor(() => {
			expect(screen.getByText("@work")).toBeInTheDocument();
			expect(screen.queryByText("@personal")).not.toBeInTheDocument();
		});
	});

	it("shows error when saving without project", async () => {
		localStorage.removeItem("yanta:lastProject:test");
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Test" } });
		fireEvent.keyDown(textarea, { key: "Enter", ctrlKey: true });

		await waitFor(() => {
			expect(screen.getByText(/Please select a project/)).toBeInTheDocument();
		});
	});

	it("ignores rapid double-save (re-entry guard)", async () => {
		const { AppendEntry } = await import("../../../bindings/yanta/internal/journal/wailsservice");
		const mockAppendEntry = AppendEntry as ReturnType<typeof vi.fn>;
		let resolveSave: (v: unknown) => void;
		mockAppendEntry.mockReturnValue(
			new Promise((resolve) => {
				resolveSave = resolve;
			}),
		);

		localStorage.setItem("yanta:lastProject:test", MOCK_PROJECTS[0].alias);
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Test note" } });
		fireEvent.keyDown(textarea, { key: "Enter", ctrlKey: true });
		fireEvent.keyDown(textarea, { key: "Enter", ctrlKey: true });

		expect(mockAppendEntry).toHaveBeenCalledTimes(1);

		resolveSave?.({ id: "abc123", content: "Test" });
	});

	it("ignores Ctrl+Enter autorepeat (event.repeat)", async () => {
		const { AppendEntry } = await import("../../../bindings/yanta/internal/journal/wailsservice");
		const mockAppendEntry = AppendEntry as ReturnType<typeof vi.fn>;
		mockAppendEntry.mockResolvedValue({ id: "abc123", content: "Test" });

		localStorage.setItem("yanta:lastProject:test", MOCK_PROJECTS[0].alias);
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Test note" } });
		fireEvent.keyDown(textarea, { key: "Enter", ctrlKey: true, repeat: true });

		expect(mockAppendEntry).not.toHaveBeenCalled();
	});

	it("shows error on failed save without unhandled rejection", async () => {
		const { AppendEntry } = await import("../../../bindings/yanta/internal/journal/wailsservice");
		const mockAppendEntry = AppendEntry as ReturnType<typeof vi.fn>;
		mockAppendEntry.mockRejectedValue(new Error("Network error"));

		const unhandledRejections: unknown[] = [];
		const handler = (e: PromiseRejectionEvent) => {
			unhandledRejections.push(e.reason);
		};
		window.addEventListener("unhandledrejection", handler);

		localStorage.setItem("yanta:lastProject:test", MOCK_PROJECTS[0].alias);
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Test note" } });
		fireEvent.keyDown(textarea, { key: "Enter", ctrlKey: true });

		await waitFor(() => {
			expect(screen.getByText(/Failed to save/)).toBeInTheDocument();
		});

		await new Promise((r) => setTimeout(r, 50));
		expect(unhandledRejections).toHaveLength(0);

		window.removeEventListener("unhandledrejection", handler);
	});

	it("disables Save and Save & New buttons while saving", async () => {
		const { AppendEntry } = await import("../../../bindings/yanta/internal/journal/wailsservice");
		const mockAppendEntry = AppendEntry as ReturnType<typeof vi.fn>;
		let resolveSave: (v: unknown) => void;
		mockAppendEntry.mockReturnValue(
			new Promise((resolve) => {
				resolveSave = resolve;
			}),
		);

		localStorage.setItem("yanta:lastProject:test", MOCK_PROJECTS[0].alias);
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Test note" } });

		const buttons = screen.getAllByRole("button");
		const saveButton = buttons.find(
			(b) => b.textContent?.includes("Save") && !b.textContent?.includes("Save & New"),
		);
		const saveNewButton = screen.getByRole("button", { name: /Save & New/ });

		expect(saveButton).not.toBeDisabled();
		expect(saveNewButton).not.toBeDisabled();

		fireEvent.click(saveButton ?? new HTMLElement());

		await waitFor(() => {
			expect(saveButton).toBeDisabled();
		});
		expect(saveNewButton).toBeDisabled();

		resolveSave?.({ id: "abc123", content: "Test" });
	});

	it("Esc with popup open dismisses popup and does NOT show discard hint", async () => {
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox") as HTMLTextAreaElement;
		fireEvent.change(textarea, { target: { value: "@" } });
		textarea.setSelectionRange(1, 1);
		fireEvent.select(textarea);

		await waitFor(() => {
			expect(screen.getByTestId("project-list")).toBeInTheDocument();
		});

		fireEvent.keyDown(textarea, { key: "Escape" });

		await waitFor(() => {
			expect(screen.queryByTestId("project-list")).not.toBeInTheDocument();
		});

		expect(screen.queryByText(/Press Esc again to discard/)).not.toBeInTheDocument();
	});

	it("shows in-window success bar with Open and Undo after save-and-close", async () => {
		localStorage.setItem("yanta:lastProject:test", MOCK_PROJECTS[0].alias);
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Test note" } });
		fireEvent.keyDown(textarea, { key: "Enter", ctrlKey: true });

		await waitFor(() => {
			expect(screen.getByText("Saved ✓")).toBeInTheDocument();
		});
		expect(screen.getByText(/to @personal/)).toBeInTheDocument();
		expect(screen.getByRole("button", { name: "Open" })).toBeInTheDocument();
		expect(screen.getByRole("button", { name: "Undo" })).toBeInTheDocument();
		// Window must NOT close immediately — the success bar has to stay actionable.
		expect(mockClose).not.toHaveBeenCalled();
	});

	describe("auto-close after save-and-close", () => {
		const saveAndWaitForSuccessBar = async () => {
			vi.useFakeTimers({ shouldAdvanceTime: true });
			localStorage.setItem("yanta:lastProject:test", MOCK_PROJECTS[0].alias);
			renderQuickCapture();

			const textarea = await screen.findByRole("textbox");
			fireEvent.change(textarea, { target: { value: "Test note" } });
			fireEvent.keyDown(textarea, { key: "Enter", ctrlKey: true });

			await screen.findByText("Saved ✓");
			return textarea;
		};

		it("stays open when text is typed during the save-and-close window", async () => {
			const textarea = await saveAndWaitForSuccessBar();

			fireEvent.change(textarea, { target: { value: "follow-up" } });
			act(() => {
				vi.advanceTimersByTime(4000);
			});

			expect(mockClose).not.toHaveBeenCalled();
			expect(screen.getByRole("textbox")).toHaveValue("follow-up");
			expect(screen.queryByRole("button", { name: "Open" })).not.toBeInTheDocument();
			expect(screen.queryByRole("button", { name: "Undo" })).not.toBeInTheDocument();
		});

		it("closes when the editor is still empty", async () => {
			await saveAndWaitForSuccessBar();

			act(() => {
				vi.advanceTimersByTime(4000);
			});

			expect(mockClose).toHaveBeenCalledTimes(1);
		});
	});

	it("Undo in the success bar calls DeleteEntry and returns to the editor", async () => {
		const { DeleteEntry } = await import("../../../bindings/yanta/internal/journal/wailsservice");
		const mockDeleteEntry = DeleteEntry as ReturnType<typeof vi.fn>;

		localStorage.setItem("yanta:lastProject:test", MOCK_PROJECTS[0].alias);
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Test note" } });
		fireEvent.keyDown(textarea, { key: "Enter", ctrlKey: true });

		const undoButton = await screen.findByRole("button", { name: "Undo" });
		fireEvent.click(undoButton);

		await waitFor(() => {
			expect(mockDeleteEntry).toHaveBeenCalledWith(
				"@personal",
				expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/),
				"abc123",
			);
		});
		// Back to the editor (bar dismissed), window still open for re-capture.
		await waitFor(() => {
			expect(screen.getByRole("button", { name: /Save & New/ })).toBeInTheDocument();
		});
		expect(mockClose).not.toHaveBeenCalled();
	});

	it("Open in the success bar emits the navigate event, focuses main window, and closes", async () => {
		const { Events } = await import("@wailsio/runtime");
		const { ShowWindow } = await import("../../../bindings/yanta/internal/system/service");

		localStorage.setItem("yanta:lastProject:test", MOCK_PROJECTS[0].alias);
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Test note" } });
		fireEvent.keyDown(textarea, { key: "Enter", ctrlKey: true });

		const openButton = await screen.findByRole("button", { name: "Open" });
		fireEvent.click(openButton);

		expect(Events.Emit).toHaveBeenCalledWith(
			"yanta/navigate/journal",
			expect.objectContaining({
				projectAlias: "@personal",
				date: expect.stringMatching(/^\d{4}-\d{2}-\d{2}$/),
			}),
		);
		expect(ShowWindow).toHaveBeenCalled();
		expect(mockClose).toHaveBeenCalled();
	});

	it("Save & New shows flash message", async () => {
		localStorage.setItem("yanta:lastProject:test", MOCK_PROJECTS[0].alias);
		renderQuickCapture();

		await waitFor(() => {
			expect(screen.getByPlaceholderText("What's on your mind?")).toBeInTheDocument();
		});

		const textarea = screen.getByRole("textbox");
		fireEvent.change(textarea, { target: { value: "Test note" } });
		fireEvent.keyDown(textarea, { key: "Enter", shiftKey: true });

		await waitFor(() => {
			expect(screen.getByText("Saved ✓")).toBeInTheDocument();
		});
	});
});
