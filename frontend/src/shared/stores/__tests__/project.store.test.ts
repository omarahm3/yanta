import { beforeEach, describe, expect, it, vi } from "vitest";
import { Project as ProjectModel } from "../../../../bindings/yanta/internal/project/models";
import { ListActive, ListArchived } from "../../../../bindings/yanta/internal/project/service";
import { useProjectStore } from "../project.store";

vi.mock("../../../../bindings/yanta/internal/project/service", () => ({
	ListActive: vi.fn(),
	ListArchived: vi.fn(),
}));

function model(id: string, name: string, alias: string): ProjectModel {
	return new ProjectModel({
		id,
		name,
		alias,
		start_date: "2024-01-01",
		created_at: "2024-01-01",
		updated_at: "2024-01-01",
	});
}

describe("project.store loadProjects", () => {
	beforeEach(() => {
		useProjectStore.setState({ currentProject: undefined, previousProject: undefined, projects: [] });
		vi.mocked(ListArchived).mockResolvedValue([]);
	});

	it("replaces current and previous projects with the freshly loaded objects", async () => {
		vi.mocked(ListActive).mockResolvedValue([model("1", "Old", "@old"), model("2", "Prev", "@prev")]);
		await useProjectStore.getState().loadProjects();
		const { projects, setCurrentProject } = useProjectStore.getState();
		setCurrentProject(projects[1]);
		setCurrentProject(projects[0]);

		vi
			.mocked(ListActive)
			.mockResolvedValue([model("1", "New", "@old"), model("2", "Prev 2", "@prev")]);
		await useProjectStore.getState().loadProjects();

		expect(useProjectStore.getState().currentProject?.name).toBe("New");
		expect(useProjectStore.getState().previousProject?.name).toBe("Prev 2");
	});
});
