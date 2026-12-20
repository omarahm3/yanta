import { render, waitFor } from "@testing-library/react";
import { System } from "@wailsio/runtime";
import { describe, expect, it, vi } from "vitest";
import { ResizeHandles } from "../ResizeHandles";

vi.mock("../../../../bindings/yanta/internal/window/service", () => ({
	IsFrameless: () => Promise.resolve(true),
}));

describe("ResizeHandles", () => {
	it("renders resize edges when the async environment reports Linux", async () => {
		vi.mocked(System.IsLinux).mockReturnValue(false);
		vi
			.mocked(System.Environment)
			.mockResolvedValue({ OS: "linux" } as Awaited<ReturnType<typeof System.Environment>>);

		const { container } = render(<ResizeHandles />);

		await waitFor(() => {
			expect(container.querySelector(".resize-handle-top")).toBeInTheDocument();
		});
	});
});
