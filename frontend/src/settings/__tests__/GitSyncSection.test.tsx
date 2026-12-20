import { render, screen } from "@testing-library/react";
import type React from "react";
import { describe, expect, it, vi } from "vitest";
import type { GitStatus } from "../../shared/hooks";
import { GitSyncSection } from "../GitSyncSection";

const baseStatus: GitStatus = {
	enabled: true,
	isRepo: true,
	clean: true,
	modified: [],
	untracked: [],
	staged: [],
	deleted: [],
	renamed: [],
	conflicted: [],
	ahead: 0,
	behind: 0,
};

function renderSection(gitStatus: GitStatus) {
	const props: React.ComponentProps<typeof GitSyncSection> = {
		gitInstalled: true,
		currentDataDir: "/home/u/.yanta",
		migrationTarget: "",
		setMigrationTarget: vi.fn(),
		isMigrating: false,
		migrationProgress: "",
		dataDirOverridden: false,
		dataDirEnvVar: "",
		gitSyncEnabled: true,
		commitInterval: 10,
		autoPush: false,
		branch: "",
		branches: [],
		currentBranch: "main",
		commitIntervalOptions: [{ value: "10", label: "10 minutes" }],
		gitStatus,
		onGitSyncToggle: vi.fn(),
		onCommitIntervalChange: vi.fn(),
		onAutoPushToggle: vi.fn(),
		onBranchChange: vi.fn(),
		onPickDirectory: vi.fn(),
		onMigration: vi.fn(),
		onSyncNow: vi.fn(),
	};
	return render(<GitSyncSection {...props} />);
}

function commandsText(): string {
	const pre = document.querySelector("pre");
	if (!pre?.textContent) throw new Error("setup commands <pre> not rendered");
	return pre.textContent;
}

describe("GitSyncSection setup instructions", () => {
	it("stages only the vault when initializing a repository", () => {
		renderSection({ ...baseStatus, isRepo: false });

		expect(screen.getByText("Not a Git repository yet")).toBeInTheDocument();
		expect(commandsText()).toContain("git add -- vault");
		expect(commandsText()).not.toContain("git add -A");
	});

	it("stages only tracked files when resolving conflict markers", () => {
		renderSection({ ...baseStatus, conflicted: ["vault/projects/@pp/doc-1.json"] });

		expect(commandsText()).toContain("git add -u");
		expect(commandsText()).not.toContain("git add -A");
	});
});
