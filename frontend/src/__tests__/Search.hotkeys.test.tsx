import { fireEvent, render, screen, waitFor } from "@testing-library/react";
import type { ReactNode } from "react";
import { vi } from "vitest";
import { DialogProvider } from "../app/context";
import { HotkeyProvider } from "../hotkeys";
import { Search } from "../search";
import { GlobalEscapeListener } from "../shared/ui/GlobalEscapeListener";

const onNavigate = vi.fn();

vi.mock("../shared/hooks/useNotification", () => ({
	useNotification: () => ({ success: vi.fn(), error: vi.fn(), info: vi.fn() }),
}));

vi.mock("../shared/hooks/useSidebarSections", () => ({
	useSidebarSections: () => [],
}));

vi.mock("../help", () => ({
	useHelp: () => ({ setPageContext: vi.fn() }),
}));

vi.mock("../project", async () => {
	const actual = await vi.importActual<typeof import("../project")>("../project");
	return {
		...actual,
		useProjectContext: () => ({
			projects: [{ id: "1", alias: "alpha", name: "Alpha" }],
			setCurrentProject: vi.fn(),
		}),
	};
});

vi.mock("../../bindings/yanta/internal/search/service", () => ({
	Query: vi.fn(async () => [
		{ id: "alpha/doc1", title: "Doc1", snippet: "Snippet 1", updated: "2025" },
		{ id: "alpha/doc2", title: "Doc2", snippet: "Snippet 2", updated: "2025" },
	]),
}));

vi.mock("../../bindings/yanta/internal/tag/service", () => ({
	ListActive: vi.fn(async () => [{ name: "t1" }]),
}));

vi.mock("../app", async (importOriginal) => {
	const actual = await importOriginal<typeof import("../app")>();
	return {
		...actual,
		Layout: ({ children }: { children: ReactNode }) => <div>{children}</div>,
	};
});

import { Query } from "../../bindings/yanta/internal/search/service";

describe("Search hotkeys", () => {
	beforeEach(() => {
		onNavigate.mockClear();
		vi.mocked(Query).mockClear();
	});

	it("renders and attaches keyboard listener", async () => {
		const spy = vi.spyOn(document, "addEventListener");

		render(
			<DialogProvider>
				<HotkeyProvider>
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		const input = await screen.findByPlaceholderText(/Search entries/);
		expect(input).toBeDefined();
		expect(spy).toHaveBeenCalledWith("keydown", expect.any(Function));

		spy.mockRestore();
	});

	it("focuses input with /", async () => {
		render(
			<DialogProvider>
				<HotkeyProvider>
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		const input = (await screen.findByPlaceholderText(/Search entries/)) as HTMLInputElement;
		input.blur();
		expect(document.activeElement).not.toBe(input);

		fireEvent.keyDown(document, { key: "/" });
		expect(document.activeElement).toBe(input);
	});

	it("navigates down with j", async () => {
		const { container } = render(
			<DialogProvider>
				<HotkeyProvider>
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		const input = (await screen.findByPlaceholderText(/Search entries/)) as HTMLInputElement;
		fireEvent.change(input, { target: { value: "test" } });
		await waitFor(() => expect(Query).toHaveBeenCalled());

		await screen.findByText("Doc1");
		const results = container.querySelectorAll('[data-result-item="true"]');
		(results[0] as HTMLElement).focus();

		fireEvent.keyDown(document, { key: "j" });
		await waitFor(() => expect(results[1]).toHaveFocus());
	});

	it("navigates up with k", async () => {
		const { container } = render(
			<DialogProvider>
				<HotkeyProvider>
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		const input = (await screen.findByPlaceholderText(/Search entries/)) as HTMLInputElement;
		fireEvent.change(input, { target: { value: "test" } });
		await waitFor(() => expect(Query).toHaveBeenCalled());

		await screen.findByText("Doc2");
		const results = container.querySelectorAll('[data-result-item="true"]');
		(results[1] as HTMLElement).focus();

		fireEvent.keyDown(document, { key: "k" });
		await waitFor(() => expect(results[0]).toHaveFocus());
	});

	it("moves to first result with Tab from search input", async () => {
		const { container } = render(
			<DialogProvider>
				<HotkeyProvider>
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		const input = (await screen.findByPlaceholderText(/Search entries/)) as HTMLInputElement;
		fireEvent.change(input, { target: { value: "test" } });
		await waitFor(() => expect(Query).toHaveBeenCalled());

		await screen.findByText("Doc1");
		input.focus();
		expect(document.activeElement).toBe(input);

		const results = container.querySelectorAll('[data-result-item="true"]');
		fireEvent.keyDown(document, { key: "Tab" });
		await waitFor(() => expect(results[0]).toHaveFocus());
	});

	it("blurs search input with Escape", async () => {
		render(
			<DialogProvider>
				<HotkeyProvider>
					<GlobalEscapeListener />
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		const input = (await screen.findByPlaceholderText(/Search entries/)) as HTMLInputElement;
		input.focus();
		expect(document.activeElement).toBe(input);

		fireEvent.keyDown(window, { key: "Escape" });
		expect(document.activeElement).not.toBe(input);
	});

	it("opens result with Enter", async () => {
		const { container } = render(
			<DialogProvider>
				<HotkeyProvider>
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		const input = (await screen.findByPlaceholderText(/Search entries/)) as HTMLInputElement;
		fireEvent.change(input, { target: { value: "test" } });
		await waitFor(() => expect(Query).toHaveBeenCalled());

		await screen.findByText("Doc1");
		const results = container.querySelectorAll('[data-result-item="true"]');
		(results[0] as HTMLElement).focus();

		fireEvent.keyDown(results[0], { key: "Enter" });
		expect(onNavigate).toHaveBeenCalledWith("document", {
			documentPath: "alpha/doc1",
		});
	});

	it("stops showing the loading skeleton when the query is cleared", async () => {
		let resolveQuery: ((value: Awaited<ReturnType<typeof Query>>) => void) | undefined;
		vi.mocked(Query).mockImplementationOnce(
			() =>
				new Promise((resolve) => {
					resolveQuery = resolve;
				}),
		);

		render(
			<DialogProvider>
				<HotkeyProvider>
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		const input = (await screen.findByPlaceholderText(/Search entries/)) as HTMLInputElement;
		fireEvent.change(input, { target: { value: "test" } });
		await waitFor(() => expect(Query).toHaveBeenCalledTimes(1));

		fireEvent.change(input, { target: { value: "" } });

		expect(await screen.findByText("Search your notes")).toBeInTheDocument();

		resolveQuery?.([]);
	});

	it("hides the result count before any query is typed", async () => {
		render(
			<DialogProvider>
				<HotkeyProvider>
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		await screen.findByPlaceholderText(/Search entries/);
		expect(
			screen.queryByText((_content, element) => {
				return element?.textContent?.match(/Found \d+ results?/) !== null;
			}),
		).not.toBeInTheDocument();
	});

	it("shows the result count after a query is submitted", async () => {
		render(
			<DialogProvider>
				<HotkeyProvider>
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		const input = (await screen.findByPlaceholderText(/Search entries/)) as HTMLInputElement;
		fireEvent.change(input, { target: { value: "test" } });
		await waitFor(() => expect(Query).toHaveBeenCalled());

		await waitFor(() => {
			const elements = screen.getAllByText((_content, element) => {
				return element?.textContent?.match(/Found \d+ results?/) !== null;
			});
			expect(elements.length).toBeGreaterThan(0);
		});
	});

	it("renders syntax operators only in the info strip, not in the placeholder", async () => {
		render(
			<DialogProvider>
				<HotkeyProvider>
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		const input = (await screen.findByPlaceholderText("Search entries...")) as HTMLInputElement;
		expect(input).toBeDefined();
		expect(input.placeholder).not.toContain("project:");
		expect(input.placeholder).not.toContain("tag:");

		expect(screen.getByText("project:alias")).toBeInTheDocument();
		expect(screen.getByText("tag:name")).toBeInTheDocument();
	});

	it("shows a no-results empty state with a clear action", async () => {
		vi.mocked(Query).mockResolvedValueOnce([]);

		render(
			<DialogProvider>
				<HotkeyProvider>
					<Search onNavigate={onNavigate} />
				</HotkeyProvider>
			</DialogProvider>,
		);

		const input = (await screen.findByPlaceholderText(/Search entries/)) as HTMLInputElement;
		fireEvent.change(input, { target: { value: "missing" } });

		await screen.findByText("No matches for “missing”");
		fireEvent.click(screen.getByRole("button", { name: "Clear search" }));

		await waitFor(() => expect(input.value).toBe(""));
	});
});
