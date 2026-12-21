import { Events } from "@wailsio/runtime";
import type React from "react";
import {
	createContext,
	useCallback,
	useContext,
	useEffect,
	useMemo,
	useRef,
	useState,
} from "react";
import { TIMEOUTS } from "../../config/timeouts";
import { DocumentServiceWrapper } from "../../shared/services/DocumentService";
import type { Document } from "../../shared/types/Document";

interface DocumentContextValue {
	documents: Document[];
	isLoading: boolean;
	error: string | null;
	loadDocuments: (projectAlias: string, includeArchived?: boolean) => Promise<void>;
	refreshDocuments: () => Promise<void>;
	selectedIndex: number;
	setSelectedIndex: (index: number) => void;
	selectNext: () => void;
	selectPrevious: () => void;
	getSelectedDocument: () => Document | null;
}

const DocumentContext = createContext<DocumentContextValue | undefined>(undefined);

export const DocumentProvider: React.FC<{ children: React.ReactNode }> = ({ children }) => {
	const [documents, setDocuments] = useState<Document[]>([]);
	const documentsRef = useRef<Document[]>([]);
	const [isLoading, setIsLoading] = useState(false);
	const [error, setError] = useState<string | null>(null);
	const [currentProjectAlias, setCurrentProjectAlias] = useState<string | null>(null);
	const [selectedIndex, setSelectedIndex] = useState(0);
	// Remember the archived filter of the last load so event-driven refreshes
	// (archive/restore/create/delete) don't silently drop back to active-only and
	// render active docs under the "Archived" header.
	const lastIncludeArchivedRef = useRef(false);
	// Monotonic request id so overlapping loadDocuments calls (e.g. rapid project
	// switching) cannot resolve out of order and render stale documents.
	const latestRequestRef = useRef(0);
	const externalChangeTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

	const fetchDocuments = useCallback(
		async (projectAlias: string, includeArchived: boolean, showLoading: boolean) => {
			const token = ++latestRequestRef.current;
			if (showLoading) setIsLoading(true);
			setError(null);
			setCurrentProjectAlias(projectAlias);
			lastIncludeArchivedRef.current = includeArchived;

			try {
				const docs = await DocumentServiceWrapper.listByProject(projectAlias, includeArchived, 0);
				if (token !== latestRequestRef.current) return;
				setDocuments(docs);
			} catch (err) {
				if (token !== latestRequestRef.current) return;
				setDocuments([]);
				setError(err instanceof Error ? err.message : "Failed to load documents");
			} finally {
				if (token === latestRequestRef.current) setIsLoading(false);
			}
		},
		[],
	);

	const loadDocuments = useCallback(
		(projectAlias: string, includeArchived: boolean = false) =>
			fetchDocuments(projectAlias, includeArchived, true),
		[fetchDocuments],
	);

	const refreshDocuments = useCallback(async () => {
		if (currentProjectAlias) {
			await fetchDocuments(currentProjectAlias, lastIncludeArchivedRef.current, false);
		}
	}, [currentProjectAlias, fetchDocuments]);

	const selectNext = useCallback(() => {
		setSelectedIndex((prev) => Math.min(prev + 1, documentsRef.current.length - 1));
	}, []);

	const selectPrevious = useCallback(() => {
		setSelectedIndex((prev) => Math.max(prev - 1, 0));
	}, []);

	const getSelectedDocument = useCallback(() => {
		if (selectedIndex >= 0 && selectedIndex < documents.length) {
			return documents[selectedIndex];
		}
		return null;
	}, [selectedIndex, documents]);

	useEffect(() => {
		documentsRef.current = documents;
	}, [documents]);

	useEffect(() => {
		if (selectedIndex >= documents.length && documents.length > 0) {
			setSelectedIndex(documents.length - 1);
		}
	}, [documents.length, selectedIndex]);

	useEffect(() => {
		const unsubscribeCreated = Events.On("yanta/entry/created", () => {
			void refreshDocuments();
		});

		const unsubscribeUpdated = Events.On("yanta/entry/updated", () => {
			void refreshDocuments();
		});

		const unsubscribeDeleted = Events.On("yanta/entry/deleted", () => {
			void refreshDocuments();
		});

		const unsubscribeRestored = Events.On("yanta/entry/restored", () => {
			void refreshDocuments();
		});

		const unsubscribeExternalChange = Events.On("yanta/entry/external-change", () => {
			if (externalChangeTimerRef.current) clearTimeout(externalChangeTimerRef.current);
			externalChangeTimerRef.current = setTimeout(() => {
				externalChangeTimerRef.current = null;
				void refreshDocuments();
			}, TIMEOUTS.externalChangeRefreshDebounceMs);
		});

		return () => {
			unsubscribeCreated();
			unsubscribeUpdated();
			unsubscribeDeleted();
			unsubscribeRestored();
			unsubscribeExternalChange();
			if (externalChangeTimerRef.current) {
				clearTimeout(externalChangeTimerRef.current);
				externalChangeTimerRef.current = null;
			}
		};
	}, [refreshDocuments]);

	const value = useMemo<DocumentContextValue>(
		() => ({
			documents,
			isLoading,
			error,
			loadDocuments,
			refreshDocuments,
			selectedIndex,
			setSelectedIndex,
			selectNext,
			selectPrevious,
			getSelectedDocument,
		}),
		[
			documents,
			isLoading,
			error,
			loadDocuments,
			refreshDocuments,
			selectedIndex,
			setSelectedIndex,
			selectNext,
			selectPrevious,
			getSelectedDocument,
		],
	);

	return <DocumentContext.Provider value={value}>{children}</DocumentContext.Provider>;
};

export const useDocumentContext = () => {
	const context = useContext(DocumentContext);
	if (!context) {
		throw new Error("useDocumentContext must be used within DocumentProvider");
	}
	return context;
};
