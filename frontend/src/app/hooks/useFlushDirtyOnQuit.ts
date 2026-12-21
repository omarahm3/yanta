import { Events } from "@wailsio/runtime";
import { useEffect } from "react";
import { flushAllDirty } from "../../shared/hooks/useAutoSave";
import { BackendLogger } from "../../shared/utils/backendLogger";

export function useFlushDirtyOnQuit(): void {
	useEffect(() => {
		const unsubscribe = Events.On("yanta/app/flush-dirty", async () => {
			try {
				await flushAllDirty();
			} catch (err) {
				BackendLogger.error("[quit] flush failed:", err);
			} finally {
				Events.Emit("yanta/app/flush-dirty:ack");
			}
		});

		return () => {
			if (unsubscribe) {
				unsubscribe();
			}
		};
	}, []);
}
