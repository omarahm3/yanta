import { fireEvent, render, screen } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { DocumentPreview } from "../DocumentPreview";

vi.mock("../../shared/hooks/useNotification", () => ({
	useNotification: () => ({ error: vi.fn() }),
}));

const openExternalUrl = vi.hoisted(() => vi.fn());
vi.mock("../../shared/utils/openExternalUrl", async (importOriginal) => ({
	...(await importOriginal<typeof import("../../shared/utils/openExternalUrl")>()),
	openExternalUrl,
}));

describe("DocumentPreview", () => {
	it("renders document blocks as read-only HTML content", () => {
		const blocksJson = JSON.stringify([
			{
				id: "h",
				type: "heading",
				props: { level: 1 },
				content: [{ type: "text", text: "Books to read", styles: {} }],
			},
			{
				id: "p",
				type: "paragraph",
				content: [{ type: "text", text: "Clean Architecture", styles: {} }],
			},
		]);

		render(<DocumentPreview blocksJson={blocksJson} />);

		expect(screen.getByText("Books to read")).toBeInTheDocument();
		expect(screen.getByText("Clean Architecture")).toBeInTheDocument();
	});

	it("strips unsafe block URLs but keeps same-host asset URLs", () => {
		const blocksJson = JSON.stringify([
			{
				id: "f",
				type: "file",
				props: { url: "javascript:alert(1)", name: "Q3 report.pdf" },
			},
			{
				id: "i",
				type: "image",
				props: { url: "/assets/p/abc.png" },
			},
		]);

		const { container } = render(<DocumentPreview blocksJson={blocksJson} />);

		expect(container.querySelector('[href^="javascript:"],[src^="javascript:"]')).toBeNull();
		expect(container.querySelector('[src$="/assets/p/abc.png"]')).not.toBeNull();
	});

	it("routes link clicks through openExternalUrl instead of navigating", () => {
		openExternalUrl.mockResolvedValue({ ok: true, url: "https://example.com/r.pdf" });
		const blocksJson = JSON.stringify([
			{ id: "f", type: "file", props: { url: "https://example.com/r.pdf", name: "Report" } },
		]);

		render(<DocumentPreview blocksJson={blocksJson} />);
		const link = screen.getByText("Report").closest("a");
		if (!link) throw new Error("expected a link");
		const notPrevented = fireEvent.click(link);

		expect(notPrevented).toBe(false);
		expect(openExternalUrl).toHaveBeenCalledWith("https://example.com/r.pdf");
	});

	it("shows an empty state when the document has no blocks", () => {
		render(<DocumentPreview blocksJson="[]" />);
		expect(screen.getByText(/empty/i)).toBeInTheDocument();
	});
});
