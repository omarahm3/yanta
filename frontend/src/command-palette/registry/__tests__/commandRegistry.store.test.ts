import { beforeEach, describe, expect, it, vi } from "vitest";
import type { Project } from "../../../shared/types";
import { useCommandRegistryStore } from "../commandRegistry.store";
import { registerCreateCommands } from "../commands/createCommands";
import type { CommandRegistryContext } from "../types";

const save = vi.hoisted(() => vi.fn());
vi.mock("../../../shared/services/DocumentService", () => ({
	DocumentServiceWrapper: { save },
}));

function project(alias: string): Project {
	return {
		id: alias,
		name: alias,
		alias,
		startDate: "2024-01-01",
		createdAt: "2024-01-01",
		updatedAt: "2024-01-01",
	};
}

function ctx(currentProject: Project): CommandRegistryContext {
	return {
		onNavigate: vi.fn(),
		handleClose: vi.fn(),
		currentProject,
		previousProject: null,
		projects: [currentProject],
		setCurrentProject: vi.fn(),
		switchToLastProject: vi.fn(),
		getSelectedDocument: () => null,
		notification: { success: vi.fn(), error: vi.fn(), info: vi.fn(), warning: vi.fn() },
		showGitError: vi.fn(),
		resetLayout: vi.fn(),
	};
}

describe("commandRegistry.store", () => {
	beforeEach(() => {
		useCommandRegistryStore.setState({ sources: {} });
		save.mockReset();
	});

	it("stores the new action even when the visible fields are unchanged", () => {
		const a = vi.fn();
		const b = vi.fn();
		const { setCommands, getAllCommands } = useCommandRegistryStore.getState();

		setCommands("create", [{ id: "new-document", text: "New Document", icon: null, action: a }]);
		setCommands("create", [{ id: "new-document", text: "New Document", icon: null, action: b }]);

		expect(getAllCommands()[0].action).toBe(b);
	});

	it("runs 'New Document' in the project registered last", async () => {
		save.mockResolvedValue("projects/@b/doc.json");
		const registry = useCommandRegistryStore.getState();

		registerCreateCommands(registry, ctx(project("@a")));
		registerCreateCommands(registry, ctx(project("@b")));

		const command = registry.getAllCommands().find((c) => c.id === "new-document");
		if (!command) throw new Error("new-document not registered");
		await command.action();

		expect(save).toHaveBeenCalledWith(expect.objectContaining({ projectAlias: "@b" }));
	});
});
