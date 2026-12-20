import { useCallback, useRef, useState } from "react";
import type { BlockNoteBlock, DocumentKind, ExcalidrawScene } from "../../shared/types/Document";
import { extractTitleFromBlocks } from "../utils/documentUtils";

interface DocumentFormData {
	title: string;
	blocks: BlockNoteBlock[];
	tags: string[];
	kind: DocumentKind;
	scene?: ExcalidrawScene;
	assets?: Record<string, string>;
}

const DEFAULT_FORM_DATA: DocumentFormData = {
	title: "",
	blocks: [],
	tags: [],
	kind: "document",
};

export const useDocumentForm = (initialData?: DocumentFormData) => {
	const [formData, setFormData] = useState<DocumentFormData>(() =>
		initialData ? { ...initialData } : { ...DEFAULT_FORM_DATA },
	);
	const formDataRef = useRef(formData);
	const [hasChanges, setHasChanges] = useState(false);
	const [formGeneration, setFormGeneration] = useState(0);

	const applyFormData = useCallback((next: DocumentFormData) => {
		formDataRef.current = next;
		setFormData(next);
	}, []);

	// React state updaters must be pure (they re-run under StrictMode and can
	// be restarted under concurrent rendering), so the dirty-flag side effect
	// lives here, against a ref mirror, not inside setFormData.
	const updateFormData = useCallback(
		(updater: (prev: DocumentFormData) => DocumentFormData) => {
			const prev = formDataRef.current;
			const next = updater(prev);
			if (prev === next) {
				return;
			}
			applyFormData(next);
			setHasChanges(true);
		},
		[applyFormData],
	);

	const setTitle = useCallback(
		(title: string) => {
			updateFormData((prev) => {
				if (prev.title === title) {
					return prev;
				}
				return { ...prev, title };
			});
		},
		[updateFormData],
	);

	const setBlocks = useCallback(
		(blocks: BlockNoteBlock[]) => {
			updateFormData((prev) => ({
				...prev,
				blocks,
				title: extractTitleFromBlocks(blocks),
			}));
		},
		[updateFormData],
	);

	const setScene = useCallback(
		(scene: ExcalidrawScene, assets: Record<string, string>) => {
			updateFormData((prev) => ({
				...prev,
				scene,
				assets,
			}));
		},
		[updateFormData],
	);

	const removeTag = useCallback(
		(tag: string) => {
			updateFormData((prev) => {
				if (!prev.tags.includes(tag)) {
					return prev;
				}
				return {
					...prev,
					tags: prev.tags.filter((t) => t !== tag),
				};
			});
		},
		[updateFormData],
	);

	const setTags = useCallback(
		(tags: string[]) => {
			updateFormData((prev) => {
				const sortedPrevTags = [...prev.tags].sort();
				const sortedNewTags = [...tags].sort();

				if (
					sortedPrevTags.length === sortedNewTags.length &&
					sortedPrevTags.every((tag, i) => tag === sortedNewTags[i])
				) {
					return prev;
				}

				return {
					...prev,
					tags: [...tags],
				};
			});
		},
		[updateFormData],
	);

	const initializeForm = useCallback(
		(data: DocumentFormData) => {
			const title =
				data.title || (data.kind === "document" ? extractTitleFromBlocks(data.blocks) : data.title);

			applyFormData({ ...data, title });
			setHasChanges(false);
			setFormGeneration((g) => g + 1);
		},
		[applyFormData],
	);

	const resetChanges = useCallback((saved: DocumentFormData) => {
		if (formDataRef.current === saved) {
			setHasChanges(false);
		}
	}, []);

	const getFormData = useCallback(() => formData, [formData]);

	return {
		formData,
		formGeneration,
		hasChanges,
		setTitle,
		setBlocks,
		setScene,
		removeTag,
		setTags,
		initializeForm,
		resetChanges,
		getFormData,
	};
};
