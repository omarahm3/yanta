import { AlertTriangle } from "lucide-react";
import React from "react";
import { Button } from "../../shared/ui";

export interface ConflictBannerProps {
	onKeepMine?: () => void;
	onReloadFromDisk?: () => void;
	deleted?: boolean;
	onRecreate?: () => void;
	compact?: boolean;
}

export const ConflictBanner: React.FC<ConflictBannerProps> = React.memo(
	({ onKeepMine, onReloadFromDisk, deleted = false, onRecreate, compact = false }) => {
		const padding = compact ? "px-4 py-2" : "px-6 py-3";

		return (
			<div
				role="alert"
				className={`flex flex-wrap items-center gap-3 border-b border-yellow/30 bg-yellow/10 ${padding} text-xs text-yellow`}
			>
				<AlertTriangle className="w-4 h-4 shrink-0" aria-hidden="true" />
				<span className="font-semibold uppercase tracking-widest">External Change</span>
				<span className="text-text-dim normal-case">
					{deleted
						? "This document was deleted outside the app."
						: compact
							? "Modified outside the app."
							: "This document was modified outside the app."}{" "}
					Autosave is paused until you choose.
				</span>
				<div className="ml-auto flex gap-2">
					{deleted && onRecreate && (
						<Button
							variant="primary"
							size="sm"
							onClick={onRecreate}
							className="text-xs font-semibold uppercase tracking-widest"
						>
							Recreate
						</Button>
					)}
					{!deleted && onKeepMine && (
						<Button
							variant="ghost"
							size="sm"
							onClick={onKeepMine}
							className="text-xs font-semibold uppercase tracking-widest"
						>
							Keep Mine
						</Button>
					)}
					{!deleted && onReloadFromDisk && (
						<Button
							variant="primary"
							size="sm"
							onClick={onReloadFromDisk}
							className="text-xs font-semibold uppercase tracking-widest"
						>
							Reload
						</Button>
					)}
				</div>
			</div>
		);
	},
);

ConflictBanner.displayName = "ConflictBanner";
