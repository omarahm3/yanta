import { act, renderHook } from "@testing-library/react";
import { describe, expect, it, vi } from "vitest";
import { useProjectStore } from "../../../shared/stores/project.store";
import type { Project } from "../../../shared/types";
import { useProjectSwitchNotification } from "../useProjectSwitchNotification";

const success = vi.hoisted(() => vi.fn());
vi.mock("../../../shared/hooks", () => ({
	useNotification: () => ({ success }),
}));

const WORK: Project = {
	id: "p2",
	alias: "@work",
	name: "Work",
	startDate: "2024-01-01",
	createdAt: "2024-01-01",
	updatedAt: "2024-01-01",
};

describe("useProjectSwitchNotification", () => {
	it("announces the stored alias without adding another '@'", () => {
		renderHook(() => useProjectSwitchNotification());

		act(() => {
			useProjectStore.setState({ currentProject: WORK });
		});

		expect(success).toHaveBeenCalledWith("Switched to @work");
	});
});
