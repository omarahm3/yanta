import { act, fireEvent, render } from "@testing-library/react";
import React from "react";
import { describe, expect, it, vi } from "vitest";

const { mockTimeouts, mockQuery, mockListActiveTags, mockNotify } = vi.hoisted(() => ({
	mockTimeouts: { searchDebounceMs: 5000 },
	mockQuery: vi.fn(() => Promise.resolve([])),
	mockListActiveTags: vi.fn(() => Promise.resolve([])),
	mockNotify: { error: vi.fn() },
}));

vi.mock("@/config/usePreferencesOverrides", async () => {
	const { SEARCH_SHORTCUTS } =
		await vi.importActual<typeof import("@/config/shortcuts")>("@/config/shortcuts");
	return {
		useMergedConfig: () => ({ timeouts: mockTimeouts, shortcuts: { search: SEARCH_SHORTCUTS } }),
	};
});

vi.mock("../../hotkeys", () => ({
	useHotkeys: vi.fn(),
}));

vi.mock("../../../bindings/yanta/internal/search/service", () => ({
	Query: (...args: unknown[]) => mockQuery(...args),
}));

vi.mock("../../../bindings/yanta/internal/tag/service", () => ({
	ListActive: (...args: unknown[]) => mockListActiveTags(...args),
}));

vi.mock("@/app", () => ({
	Layout: ({ children }: { children: React.ReactNode }) => <div>{children}</div>,
	GranularErrorBoundary: ({ children }: { children: React.ReactNode }) => <>{children}</>,
}));

vi.mock("../../help", () => ({
	useHelp: () => ({ setPageContext: vi.fn() }),
}));

vi.mock("../../project", () => ({
	useProjectContext: () => ({
		currentProject: null,
		projects: [],
		setCurrentProject: vi.fn(),
	}),
}));

vi.mock("../../shared/hooks", () => ({
	useNotification: () => mockNotify,
	useSidebarSections: () => [],
}));

vi.mock("../../shared/hooks/useLifoEscape", () => ({
	useLifoEscape: vi.fn(),
}));

vi.mock("../../../shared/utils/backendLogger", async (importOriginal) => {
	const actual = await importOriginal<typeof import("../../../shared/utils/backendLogger")>()();
	return { ...actual, error: vi.fn(), warn: vi.fn() };
});

vi.mock("../../../shared/ui", () => ({
	Button: ({ children, ...props }: React.ButtonHTMLAttributes<HTMLButtonElement>) => (
		<button type="button" {...props}>
			{children}
		</button>
	),
	EmptyState: () => <div>empty</div>,
	Input: React.forwardRef<HTMLInputElement, React.InputHTMLAttributes<HTMLInputElement>>(
		(props, ref) => <input ref={ref} {...props} />,
	),
}));

import { Search } from "../SearchPage";

describe("Search debounce config", () => {
	it("re-arms the debounce timer when searchDebounceMs changes", async () => {
		vi.useFakeTimers();
		mockTimeouts.searchDebounceMs = 5000;

		const { rerender, container } = render(<Search onNavigate={vi.fn()} />);
		const input = container.querySelector("input");
		if (!input) throw new Error("search input not rendered");

		fireEvent.change(input, { target: { value: "abc" } });

		mockTimeouts.searchDebounceMs = 50;
		rerender(<Search onNavigate={vi.fn()} />);

		await act(async () => {
			vi.advanceTimersByTime(100);
		});

		expect(mockQuery).toHaveBeenCalledTimes(1);
		vi.useRealTimers();
	});
});

describe("Search page Tab handling", () => {
	it("lets Tab through natively when there are no results", () => {
		mockQuery.mockResolvedValue([]);
		const { container } = render(<Search onNavigate={vi.fn()} />);
		const input = container.querySelector("input");
		if (!input) throw new Error("search input not rendered");
		input.focus();

		const notPrevented = fireEvent.keyDown(input, { key: "Tab" });

		expect(notPrevented).toBe(true);
		expect(document.activeElement).toBe(input);
	});
});
