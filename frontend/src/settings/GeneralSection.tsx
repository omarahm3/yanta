import React from "react";
import type { SystemInfo } from "../shared/types";
import { SettingsSection, Toggle } from "../shared/ui";

interface GeneralSectionProps {
	systemInfo: SystemInfo | null;
	keepInBackground: boolean;
	startHidden: boolean;
	linuxWindowMode: string;
	onKeepInBackgroundToggle: (enabled: boolean) => void;
	onStartHiddenToggle: (enabled: boolean) => void;
	onLinuxWindowModeToggle: (frameless: boolean) => void;
}

export const GeneralSection = React.forwardRef<HTMLDivElement, GeneralSectionProps>(
	(
		{
			systemInfo,
			keepInBackground,
			startHidden,
			linuxWindowMode,
			onKeepInBackgroundToggle,
			onStartHiddenToggle,
			onLinuxWindowModeToggle,
		},
		ref,
	) => {
		const platform = systemInfo?.app?.platform ?? "";
		const isLinux = platform.includes("linux");
		const restoreHint = "Press Ctrl+Shift+Y, click the tray icon, or launch YANTA again to restore.";

		return (
			<div ref={ref}>
				<SettingsSection id="general" title="General" subtitle="Application behavior settings">
					<div className="space-y-4">
						<div className="flex items-center justify-between">
							<div>
								<div className="text-sm text-text">Keep running in background when closed</div>
								<div className="text-xs text-text-dim">
									When enabled, closing the window will hide YANTA instead of quitting. {restoreHint}
								</div>
							</div>
							<Toggle
								label="Keep running in background when closed"
								checked={keepInBackground}
								onChange={onKeepInBackgroundToggle}
							/>
						</div>

						<div className="flex items-center justify-between">
							<div>
								<div className="text-sm text-text">Start hidden in background</div>
								<div className="text-xs text-text-dim">
									When enabled, YANTA will start hidden. {restoreHint} Requires "Keep running in background"
									to be enabled.
								</div>
							</div>
							<Toggle
								label="Start hidden in background"
								checked={startHidden}
								onChange={onStartHiddenToggle}
								disabled={!keepInBackground}
							/>
						</div>

						{isLinux && (
							<div className="flex items-center justify-between">
								<div>
									<div className="text-sm text-text">Frameless window mode</div>
									<div className="text-xs text-text-dim">
										Remove window borders and title bar for a cleaner look. You can drag the window using the
										custom title bar and resize from edges.
										<span className="text-yellow"> Requires restart to take effect.</span>
									</div>
								</div>
								<Toggle
									label="Frameless window mode"
									checked={linuxWindowMode === "frameless"}
									onChange={onLinuxWindowModeToggle}
								/>
							</div>
						)}
					</div>
				</SettingsSection>
			</div>
		);
	},
);

GeneralSection.displayName = "GeneralSection";
