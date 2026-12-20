import { act, render, waitFor } from "@testing-library/react";
import { Events } from "@wailsio/runtime";
import { beforeEach, describe, expect, it, vi } from "vitest";
import { useDocumentCountStore } from "../../shared/stores/documentCount.store";
import { DocumentCountStoreInit } from "../DocumentCountStoreInit";

vi.mock("../../../bindings/yanta/internal/project/service", () => ({
	GetAllDocumentCounts: vi.fn(() => Promise.resolve({ p1: 2 })),
}));

type Listener = (event: { data: unknown }) => void;

function listenerFor(name: string): Listener {
	const call = vi.mocked(Events.On).mock.calls.find(([eventName]) => eventName === name);
	if (!call) throw new Error(`${name} listener not registered`);
	return call[1] as unknown as Listener;
}

describe("DocumentCountStoreInit", () => {
	beforeEach(() => {
		vi.mocked(Events.On).mockClear();
		useDocumentCountStore.setState({ counts: new Map() });
	});

	it("applies Go-shaped entry and project events to the counts", async () => {
		render(<DocumentCountStoreInit />);
		await waitFor(() => expect(useDocumentCountStore.getState().counts.get("p1")).toBe(2));

		act(() =>
			listenerFor("yanta/entry/created")({
				data: { path: "projects/@a/doc.json", projectId: "p1", title: "Doc" },
			}),
		);
		expect(useDocumentCountStore.getState().counts.get("p1")).toBe(3);

		act(() => listenerFor("yanta/project/deleted")({ data: { id: "p1", name: "A" } }));
		expect(useDocumentCountStore.getState().counts.has("p1")).toBe(false);
	});
});
