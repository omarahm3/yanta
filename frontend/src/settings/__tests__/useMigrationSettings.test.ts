import { act, renderHook } from "@testing-library/react";
import { beforeEach, describe, expect, it, vi } from "vitest";
import {
	MigrationConflictInfo,
	MigrationStrategy,
} from "../../../bindings/yanta/internal/migration/models";
import {
	CheckMigrationConflicts,
	MigrateToGitDirectory,
	ValidateMigrationTarget,
} from "../../../bindings/yanta/internal/system/service";
import { useMigrationSettings } from "../useMigrationSettings";

vi.mock("../../../bindings/yanta/internal/system/service", () => ({
	CheckMigrationConflicts: vi.fn(),
	MigrateToGitDirectory: vi.fn(),
	OpenDirectoryDialog: vi.fn(),
	ValidateMigrationTarget: vi.fn(),
}));

const notification = { success: vi.fn(), error: vi.fn() };
vi.mock("../../shared/hooks", () => ({
	useNotification: () => notification,
}));

const target = "/home/u/notes-repo";

async function startMigration() {
	const hook = renderHook(() => useMigrationSettings());
	act(() => hook.result.current.setMigrationTarget(target));
	await act(() => hook.result.current.handleMigration());
	return hook;
}

describe("useMigrationSettings", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		vi.mocked(ValidateMigrationTarget).mockResolvedValue(undefined);
		vi.mocked(MigrateToGitDirectory).mockResolvedValue(undefined);
	});

	it("asks for a strategy on conflict and migrates only with the chosen one", async () => {
		vi.mocked(CheckMigrationConflicts).mockResolvedValue(
			new MigrationConflictInfo({
				hasConflict: true,
				localPath: "/home/u/.yanta",
				targetPath: target,
			}),
		);

		const hook = await startMigration();

		expect(MigrateToGitDirectory).not.toHaveBeenCalled();
		expect(hook.result.current.showConflictDialog).toBe(true);

		await act(() => hook.result.current.handleConflictConfirm(MigrationStrategy.StrategyMergeBoth));

		expect(MigrateToGitDirectory).toHaveBeenCalledExactlyOnceWith(
			target,
			MigrationStrategy.StrategyMergeBoth,
		);
	});

	it("sends no strategy when there is no conflict", async () => {
		vi.mocked(CheckMigrationConflicts).mockResolvedValue(
			new MigrationConflictInfo({
				hasConflict: false,
				localPath: "/home/u/.yanta",
				targetPath: target,
			}),
		);

		await startMigration();

		expect(MigrateToGitDirectory).toHaveBeenCalledExactlyOnceWith(target, MigrationStrategy.$zero);
	});
});
