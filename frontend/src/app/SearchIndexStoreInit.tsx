import { Events } from "@wailsio/runtime";
import { useEffect } from "react";
import { useSearchIndexStore } from "../search-index/searchIndex.store";

/**
 * Vault-mutation events after which the client search index should be rebuilt.
 * `yanta/vault/reindexed` fires after a git-sync pull or a manual reindex so the
 * index stays fresh across devices (see the backend indexer/sync paths).
 * Document created/updated/deleted events carry a path and update one record.
 */
const VAULT_CHANGE_EVENTS = [
	"yanta/entry/restored",
	"yanta/entry/moved",
	"yanta/entry/external-change",
	"yanta/vault/reindexed",
];

/**
 * Builds the client-side full-text search index once on boot and keeps it fresh
 * by rebuilding (debounced) whenever the vault changes. Mounted inside
 * AppProviders, so it never runs in the stripped-down quick-capture window.
 */
export function SearchIndexStoreInit() {
	useEffect(() => {
		void useSearchIndexStore.getState().build();
	}, []);

	useEffect(() => {
		const store = () => useSearchIndexStore.getState();
		const schedule = () => store().scheduleRebuild();
		// ponytail: journal saves still trigger a full rebuild; add an ExportJournalEntry binding if journal typing stutters
		const upsert = (data: { path?: string; type?: string } | undefined) => {
			if (data?.path && data.type !== "journal") void store().upsertDocument(data.path);
			else schedule();
		};
		const unsubscribers = [
			...VAULT_CHANGE_EVENTS.map((name) => Events.On(name, schedule)),
			Events.On("yanta/entry/created", (ev) => upsert(ev.data)),
			Events.On("yanta/entry/updated", (ev) => upsert(ev.data)),
			Events.On("yanta/entry/deleted", (ev) => {
				if (ev.data?.path) store().removeDocument(ev.data.path);
				else schedule();
			}),
		];
		return () => {
			for (const unsub of unsubscribers) unsub?.();
		};
	}, []);

	return null;
}
