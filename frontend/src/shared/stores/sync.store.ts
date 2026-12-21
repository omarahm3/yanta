import { create } from "zustand";
import { type SyncResult, SyncStatus } from "../../../bindings/yanta/internal/git/models";
import { SyncNow } from "../../../bindings/yanta/internal/system/service";
import { recordCommandInFlightDelta } from "../monitoring/appMonitor";

const LAST_SYNC_KEY = "yanta.gitSync.lastSync";

export type SyncOutcome = SyncStatus | "error";

export interface SyncNotifier {
	info: (message: string) => void;
	success: (message: string) => void;
	warning: (message: string) => void;
	error: (message: string) => void;
}

const FAILED_STATUSES: ReadonlySet<SyncStatus> = new Set([
	SyncStatus.SyncStatusPushFailed,
	SyncStatus.SyncStatusConflict,
	SyncStatus.SyncStatusError,
]);

export function reportSyncResult(result: SyncResult | null, notify: SyncNotifier): void {
	if (!result) {
		notify.info("Sync completed");
		return;
	}
	switch (result.status) {
		case SyncStatus.SyncStatusNoChanges:
			notify.info(result.message || "No changes to sync");
			break;
		case SyncStatus.SyncStatusUpToDate:
			notify.info(result.message || "Already in sync with remote");
			break;
		case SyncStatus.SyncStatusCommitted:
			notify.success(result.message || `Committed ${result.filesChanged} file(s)`);
			break;
		case SyncStatus.SyncStatusSynced:
			notify.success(result.message || `Synced ${result.filesChanged} file(s) to remote`);
			break;
		case SyncStatus.SyncStatusPushFailed:
			notify.warning(result.message || "Committed locally, but push failed");
			break;
		case SyncStatus.SyncStatusConflict:
			notify.error("Merge conflict detected. Please resolve conflicts manually.");
			break;
		case SyncStatus.SyncStatusError:
			notify.error(result.message || "Sync failed");
			break;
		default:
			notify.success(result.message || "Sync completed");
	}
}

interface SyncStoreState {
	inProgress: boolean;
	lastSynced: { at: number; status: SyncOutcome } | null;
	status: SyncOutcome | null;
	lastError: string | null;
	syncNow: () => Promise<SyncResult | null | undefined>;
	refreshStatus: () => void;
	setLastSync: (sync: { at: number; status: SyncOutcome } | null) => void;
	setLastError: (error: string | null) => void;
	setInProgress: (inProgress: boolean) => void;
	reset: () => void;
}

function readPersistedLastSync(): { at: number; status: SyncOutcome } | null {
	try {
		const raw = localStorage.getItem(LAST_SYNC_KEY);
		if (!raw) return null;
		const parsed = JSON.parse(raw);
		// Guard against corrupted/outdated persisted shape so the UI never renders
		// "NaNd ago" from a bad `at`.
		if (
			parsed &&
			typeof parsed === "object" &&
			typeof parsed.at === "number" &&
			Number.isFinite(parsed.at) &&
			typeof parsed.status === "string"
		) {
			return parsed as { at: number; status: SyncOutcome };
		}
		return null;
	} catch {
		return null;
	}
}

function persistLastSync(sync: { at: number; status: SyncOutcome } | null) {
	try {
		if (sync) {
			localStorage.setItem(LAST_SYNC_KEY, JSON.stringify(sync));
		} else {
			localStorage.removeItem(LAST_SYNC_KEY);
		}
	} catch {
		// non-fatal: last-sync display just won't persist
	}
}

export const useSyncStore = create<SyncStoreState>((set, get) => ({
	inProgress: false,
	lastSynced: readPersistedLastSync(),
	status: null,
	lastError: null,
	syncNow: async () => {
		if (get().inProgress) return undefined;
		set({ inProgress: true });
		recordCommandInFlightDelta("syncNow", 1);
		try {
			const result = await SyncNow();
			if (!result) {
				const lastSynced = { at: Date.now(), status: SyncStatus.SyncStatusSynced as SyncOutcome };
				set({ lastSynced, status: SyncStatus.SyncStatusSynced, lastError: null });
				persistLastSync(lastSynced);
				return null;
			}
			if (FAILED_STATUSES.has(result.status)) {
				set({ status: result.status, lastError: result.message || result.status });
				return result;
			}
			const lastSynced = { at: Date.now(), status: result.status as SyncOutcome };
			set({ lastSynced, status: result.status, lastError: null });
			persistLastSync(lastSynced);
			return result;
		} catch (err) {
			set({ status: "error", lastError: String(err) });
			throw err;
		} finally {
			recordCommandInFlightDelta("syncNow", -1);
			set({ inProgress: false });
		}
	},
	refreshStatus: () => {
		set({ lastSynced: readPersistedLastSync() });
	},
	setLastSync: (sync) => {
		set({ lastSynced: sync });
		persistLastSync(sync);
	},
	setLastError: (error) => set({ lastError: error }),
	setInProgress: (inProgress) => set({ inProgress }),
	reset: () =>
		set({
			inProgress: false,
			lastSynced: readPersistedLastSync(),
			status: null,
			lastError: null,
		}),
}));
