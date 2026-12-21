import React from "react";
import type { SystemInfo } from "../shared/types";
import { Label, Select, type SelectOption, SettingsSection } from "../shared/ui";

interface LoggingSectionProps {
	systemInfo: SystemInfo | null;
	logLevelOptions: SelectOption[];
	onLogLevelChange: (level: string) => void;
}

export const LoggingSection = React.forwardRef<HTMLDivElement, LoggingSectionProps>(
	({ systemInfo, logLevelOptions, onLogLevelChange }, ref) => {
		return (
			<div ref={ref}>
				<SettingsSection
					id="logging"
					title="Diagnostics"
					subtitle="Configure application logging and troubleshooting"
				>
					<div className="space-y-4">
						<div className="space-y-2">
							<Label htmlFor="logging-level" variant="uppercase">
								Log Level
							</Label>
							<Select
								id="logging-level"
								value={systemInfo?.app.logLevel || "info"}
								onChange={onLogLevelChange}
								options={logLevelOptions}
							/>
							<div className="text-xs text-text-dim">
								Current level:{" "}
								<span className="font-mono text-accent">{systemInfo?.app.logLevel || "info"}</span>
							</div>
						</div>
					</div>
				</SettingsSection>
			</div>
		);
	},
);

LoggingSection.displayName = "LoggingSection";
