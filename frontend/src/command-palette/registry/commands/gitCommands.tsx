import { CloudDownload, CloudUpload, GitCommit } from "lucide-react";
import { GitPull, GitPush } from "../../../../bindings/yanta/internal/system/service";
import { recordCommandInFlightDelta } from "../../../shared/monitoring/appMonitor";
import { reportSyncResult, useSyncStore } from "../../../shared/stores/sync.store";
import type { CommandOption } from "../../../shared/ui";
import { getShortcutForCommand } from "../../../shared/utils/shortcuts";
import type { CommandRegistry, CommandRegistryContext } from "../types";

let gitPullInFlight = false;

export function registerGitCommands(registry: CommandRegistry, ctx: CommandRegistryContext): void {
	const { handleClose, notification, showGitError } = ctx;
	const commands: CommandOption[] = [
		{
			id: "git-sync",
			icon: <GitCommit className="text-lg" />,
			text: "Git Sync",
			hint: "Fetch, pull, commit, push",
			shortcut: getShortcutForCommand("git-sync"),
			group: "Git",
			keywords: ["save", "backup", "commit", "push"],
			action: async () => {
				handleClose();
				if (useSyncStore.getState().inProgress) {
					notification.info("Sync is already in progress");
					return;
				}
				try {
					const result = await useSyncStore.getState().syncNow();
					if (result === undefined) {
						return;
					}
					reportSyncResult(result, notification);
				} catch (err) {
					showGitError(err);
				}
			},
		},
		{
			id: "git-push",
			icon: <CloudUpload className="text-lg" />,
			text: "Git Push",
			hint: "Push to remote",
			group: "Git",
			action: async () => {
				handleClose();
				try {
					await GitPush();
					notification.success("Pushed to remote successfully");
				} catch (err) {
					showGitError(err);
				}
			},
		},
		{
			id: "git-pull",
			icon: <CloudDownload className="text-lg" />,
			text: "Git Pull",
			hint: "Pull from remote (rebase)",
			group: "Git",
			action: async () => {
				handleClose();
				if (gitPullInFlight) {
					notification.info("Pull is already in progress");
					return;
				}
				gitPullInFlight = true;
				recordCommandInFlightDelta("gitPull", 1);
				try {
					await GitPull();
					notification.success("Pulled from remote successfully");
				} catch (err) {
					showGitError(err);
				} finally {
					recordCommandInFlightDelta("gitPull", -1);
					gitPullInFlight = false;
				}
			},
		},
	];
	registry.setCommands("git", commands);
}
