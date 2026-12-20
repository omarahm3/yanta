import { fireEvent, render, screen } from "@testing-library/react";
import type React from "react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { EditorSection } from "../EditorSection";
import { GeneralSection } from "../GeneralSection";

vi.mock("../../shared/ui/Toast", () => ({
	ToastProvider: ({ children }: { children: React.ReactNode }) => <>{children}</>,
	useToast: () => ({
		show: vi.fn(),
		success: vi.fn(),
		error: vi.fn(),
		info: vi.fn(),
		warning: vi.fn(),
		dismiss: vi.fn(),
		dismissAll: vi.fn(),
	}),
}));

describe("EditorSection (MRG-363)", () => {
	const mockOnChange = vi.fn();

	beforeEach(() => {
		vi.clearAllMocks();
	});

	it("renders editor settings controls", () => {
		render(<EditorSection editorPrefs={{}} onEditorPrefsChange={mockOnChange} />);

		expect(screen.getByText("Font Size")).toBeInTheDocument();
		expect(screen.getByText("Font Family")).toBeInTheDocument();
		expect(screen.getByText("Line Width")).toBeInTheDocument();
		expect(screen.getByText("Spellcheck")).toBeInTheDocument();
	});

	it("renders with default values", () => {
		render(<EditorSection editorPrefs={{}} onEditorPrefsChange={mockOnChange} />);

		expect(screen.getByText("Font Size")).toBeInTheDocument();
		expect(screen.getByText("Font Family")).toBeInTheDocument();
		expect(screen.getByText("Line Width")).toBeInTheDocument();
		expect(screen.getByText("Spellcheck")).toBeInTheDocument();
	});

	it("calls onEditorPrefsChange when spellcheck is toggled", () => {
		render(<EditorSection editorPrefs={{ spellcheck: true }} onEditorPrefsChange={mockOnChange} />);

		const spellcheckToggle = screen.getByRole("switch");
		fireEvent.click(spellcheckToggle);

		expect(mockOnChange).toHaveBeenCalledWith(expect.objectContaining({ spellcheck: false }));
	});
});

describe("GeneralSection background behaviour", () => {
	const renderFor = (platform: string) =>
		render(
			<GeneralSection
				systemInfo={{ app: { platform } } as never}
				keepInBackground={false}
				startHidden={false}
				linuxWindowMode="normal"
				onKeepInBackgroundToggle={vi.fn()}
				onStartHiddenToggle={vi.fn()}
				onLinuxWindowModeToggle={vi.fn()}
			/>,
		);

	it.each(["darwin", "linux", "windows"])("renders the background toggles on %s", (platform) => {
		renderFor(platform);

		expect(screen.getByText("Keep running in background when closed")).toBeInTheDocument();
		expect(screen.getByText("Start hidden in background")).toBeInTheDocument();
		expect(screen.getAllByText(/launch YANTA again to restore/)).toHaveLength(2);
	});

	it("does not offer the unimplemented launch at startup toggle", () => {
		renderFor("windows");

		expect(screen.queryByText("Launch at startup")).not.toBeInTheDocument();
	});
});
