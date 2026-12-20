import { Events } from "@wailsio/runtime";
import { useEffect, useMemo } from "react";
import { create } from "zustand";
import type { PersistStorage } from "zustand/middleware";
import { persist } from "zustand/middleware";
import { getDocument } from "../services/DocumentService";
import { BackendLogger } from "../utils/backendLogger";
import { vaultStorageKey } from "../utils/vaultStorageKey";

const STORAGE_KEY = vaultStorageKey("yanta_recent_documents");
const MAX_RECENT_DOCUMENTS = 10;

export interface RecentDocument {
	path: string;
	title: string;
	projectAlias: string;
	lastOpened: number;
}

function validateRecentDocuments(data: unknown): RecentDocument[] | null {
	if (!Array.isArray(data)) {
		return null;
	}
	return data.filter(
		(doc): doc is RecentDocument =>
			typeof doc === "object" &&
			doc !== null &&
			typeof doc.path === "string" &&
			typeof doc.title === "string" &&
			typeof doc.projectAlias === "string" &&
			typeof doc.lastOpened === "number",
	);
}

interface RecentDocumentsState {
	documents: RecentDocument[];
	addRecentDocument: (doc: Omit<RecentDocument, "lastOpened">) => void;
	removeRecentDocument: (path: string) => void;
	renameRecentDocument: (oldPath: string, newPath: string, projectAlias: string) => void;
	clearRecentDocuments: () => void;
	updateRecentDocumentTitle: (path: string, title: string) => void;
	setDocuments: (docs: RecentDocument[]) => void;
}

function areRecentDocumentsEqual(a: RecentDocument[], b: RecentDocument[]): boolean {
	if (a.length !== b.length) {
		return false;
	}
	for (let i = 0; i < a.length; i++) {
		if (
			a[i].path !== b[i].path ||
			a[i].title !== b[i].title ||
			a[i].projectAlias !== b[i].projectAlias ||
			a[i].lastOpened !== b[i].lastOpened
		) {
			return false;
		}
	}
	return true;
}

function parseStoredDocuments(raw: string): RecentDocument[] | null {
	try {
		const parsed = JSON.parse(raw) as unknown;
		if (
			typeof parsed === "object" &&
			parsed !== null &&
			"version" in parsed &&
			parsed.version === 1 &&
			"documents" in parsed
		) {
			return validateRecentDocuments(parsed.documents);
		}
		// Legacy format: raw array
		if (Array.isArray(parsed)) {
			return validateRecentDocuments(parsed);
		}
		return null;
	} catch {
		return null;
	}
}

async function refreshRecentDocuments(docs: RecentDocument[]): Promise<void> {
	const results = await Promise.all(
		docs.map(async (doc): Promise<[string, string | null]> => {
			try {
				const fetched = await getDocument(doc.path);
				if (fetched.deletedAt) return [doc.path, null];
				return [doc.path, fetched.title || doc.title];
			} catch (err) {
				const message = err instanceof Error ? err.message : String(err ?? "");
				if (message.includes("document not found")) {
					BackendLogger.info("[useRecentDocuments] dropping stale recent:", doc.path);
					return [doc.path, null];
				}
				BackendLogger.error("[useRecentDocuments] Error fetching document:", err);
				return [doc.path, doc.title];
			}
		}),
	);
	const titles = new Map(results);
	const { documents, setDocuments } = useRecentDocumentsStore.getState();
	const next = documents.flatMap((d) => {
		if (!titles.has(d.path)) return [d];
		const title = titles.get(d.path);
		return title == null ? [] : [{ ...d, title }];
	});
	if (!areRecentDocumentsEqual(next, documents)) setDocuments(next);
}

const recentDocumentsStorage: PersistStorage<{ documents: RecentDocument[] }> = {
	getItem: (name: string) => {
		try {
			const raw = localStorage.getItem(name);
			if (!raw) return null;
			const documents = parseStoredDocuments(raw);
			return documents !== null ? { state: { documents } } : null;
		} catch (err) {
			BackendLogger.error("[recentDocuments.store] Failed to load:", err);
			return null;
		}
	},
	setItem: (name: string, value: { state: { documents: RecentDocument[] } }) => {
		try {
			if (value.state.documents.length === 0) {
				localStorage.removeItem(name);
			} else {
				localStorage.setItem(name, JSON.stringify({ version: 1, documents: value.state.documents }));
			}
		} catch (err) {
			BackendLogger.error("[recentDocuments.store] Failed to save:", err);
		}
	},
	removeItem: (name: string) => {
		try {
			localStorage.removeItem(name);
		} catch (err) {
			BackendLogger.error("[recentDocuments.store] Failed to clear:", err);
		}
	},
};

export const useRecentDocumentsStore = create<RecentDocumentsState>()(
	persist(
		(set) => ({
			documents: [],
			addRecentDocument: (doc) => {
				const newDoc: RecentDocument = {
					...doc,
					lastOpened: Date.now(),
				};
				set((state) => {
					const existingIndex = state.documents.findIndex((d) => d.path === doc.path);
					const updated =
						existingIndex >= 0
							? [newDoc, ...state.documents.filter((_, i) => i !== existingIndex)]
							: [newDoc, ...state.documents];
					return { documents: updated.slice(0, MAX_RECENT_DOCUMENTS) };
				});
			},
			removeRecentDocument: (path) => {
				set((state) => ({
					documents: state.documents.filter((d) => d.path !== path),
				}));
			},
			renameRecentDocument: (oldPath, newPath, projectAlias) => {
				set((state) => {
					if (!state.documents.some((d) => d.path === oldPath)) return state;
					return {
						documents: state.documents
							.filter((d) => d.path !== newPath)
							.map((d) => (d.path === oldPath ? { ...d, path: newPath, projectAlias } : d)),
					};
				});
			},
			clearRecentDocuments: () => {
				try {
					localStorage.removeItem(STORAGE_KEY);
				} catch (err) {
					BackendLogger.error("[recentDocuments.store] Failed to clear localStorage:", err);
				}
				set({ documents: [] });
			},
			updateRecentDocumentTitle: (path, title) => {
				set((state) => {
					const idx = state.documents.findIndex((d) => d.path === path);
					if (idx < 0) return state;
					if (state.documents[idx].title === title) return state;
					const updated = [...state.documents];
					updated[idx] = { ...updated[idx], title };
					return { documents: updated };
				});
			},
			setDocuments: (docs) => set({ documents: docs }),
		}),
		{
			name: STORAGE_KEY,
			storage: recentDocumentsStorage,
			partialize: (s) => ({ documents: s.documents }),
			onRehydrateStorage: () => (state) => {
				if (state && state.documents.length > 0) void refreshRecentDocuments(state.documents);
			},
		},
	),
);

export interface UseRecentDocumentsReturn {
	recentDocuments: RecentDocument[];
	addRecentDocument: (doc: Omit<RecentDocument, "lastOpened">) => void;
	removeRecentDocument: (path: string) => void;
	clearRecentDocuments: () => void;
}

export function useRecentDocuments(): UseRecentDocumentsReturn {
	const documents = useRecentDocumentsStore((s) => s.documents);
	const addRecentDocument = useRecentDocumentsStore((s) => s.addRecentDocument);
	const removeRecentDocument = useRecentDocumentsStore((s) => s.removeRecentDocument);
	const clearRecentDocuments = useRecentDocumentsStore((s) => s.clearRecentDocuments);
	const updateRecentDocumentTitle = useRecentDocumentsStore((s) => s.updateRecentDocumentTitle);
	const renameRecentDocument = useRecentDocumentsStore((s) => s.renameRecentDocument);

	// Cross-tab sync + event subscriptions: single effect for external listeners
	useEffect(() => {
		const handleStorage = (e: StorageEvent) => {
			if (e.key === STORAGE_KEY) {
				useRecentDocumentsStore.persist?.rehydrate();
			}
		};
		window.addEventListener("storage", handleStorage);
		const unsubUpdated = Events.On("yanta/entry/updated", (ev) => {
			if (ev.data?.path && ev.data?.title) {
				updateRecentDocumentTitle(ev.data.path, ev.data.title);
			}
		});
		const unsubDeleted = Events.On("yanta/entry/deleted", (ev) => {
			if (ev.data?.path) {
				removeRecentDocument(ev.data.path);
			}
		});
		const unsubMoved = Events.On("yanta/entry/moved", (ev) => {
			if (ev.data?.path && ev.data?.newPath) {
				renameRecentDocument(ev.data.path, ev.data.newPath, ev.data.newPath.split("/")[1]);
			}
		});
		return () => {
			window.removeEventListener("storage", handleStorage);
			unsubUpdated();
			unsubDeleted();
			unsubMoved();
		};
	}, [updateRecentDocumentTitle, removeRecentDocument, renameRecentDocument]);

	return useMemo<UseRecentDocumentsReturn>(
		() => ({
			recentDocuments: documents,
			addRecentDocument,
			removeRecentDocument,
			clearRecentDocuments,
		}),
		[documents, addRecentDocument, removeRecentDocument, clearRecentDocuments],
	);
}
