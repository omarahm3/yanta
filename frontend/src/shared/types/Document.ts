import type * as documentModels from "../../../bindings/yanta/internal/document/models";
import { BackendLogger } from "../utils/backendLogger";

type BlockNoteStyleValue = boolean | string | number;

export interface BlockNoteContent {
	type: string;
	text?: string;
	styles?: Record<string, BlockNoteStyleValue>;
	href?: string;
	content?: BlockNoteContent[];
}

type BlockNotePropValue = string | number | boolean | null;

export interface BlockNoteBlock {
	id: string;
	type: string;
	props?: Record<string, BlockNotePropValue>;
	content?: BlockNoteContent[];
	children?: BlockNoteBlock[];
}

export interface DocumentMeta {
	project: string;
	title: string;
	tags: string[];
	aliases: string[];
	created: string;
	updated: string;
	archived?: boolean;
}

export type DocumentKind = "document" | "canvas";

export interface Document {
	path: string;
	projectAlias: string;
	title: string;
	kind: DocumentKind;
	blocks: BlockNoteBlock[];
	scene?: ExcalidrawScene;
	assets?: Record<string, string>;
	tags: string[];
	created: Date;
	updated: Date;
	deletedAt?: string;
	hasCode?: boolean;
	hasImages?: boolean;
	hasLinks?: boolean;
}

export interface ExcalidrawScene {
	elements: ExcalidrawElement[];
	appState?: Record<string, unknown>;
	files?: Record<string, ExcalidrawFile>;
}

export interface ExcalidrawElement {
	id: string;
	type: string;
	[key: string]: unknown;
}

export interface ExcalidrawFile {
	id: string;
	dataURL?: string;
	mimeType?: string;
	[key: string]: unknown;
}

export interface DocumentWithTags extends Document {
	allTags: string[];
}

export interface SaveDocumentRequest {
	path?: string;
	projectAlias: string;
	title: string;
	kind?: DocumentKind;
	blocks?: BlockNoteBlock[];
	scene?: ExcalidrawScene;
	assets?: Record<string, string>;
	tags: string[];
	expectedHash?: string;
	recreate?: boolean;
}

function parseTimestamp(value: string, field: "created_at" | "updated_at", path: string): Date {
	const date = new Date(value);
	if (value === "" || Number.isNaN(date.getTime())) {
		throw new Error(`Document ${path}: invalid ${field} "${value}"`);
	}
	return date;
}

function parseKind(value: string, path: string): DocumentKind {
	if (value === "document" || value === "canvas") {
		return value;
	}
	throw new Error(`Document ${path}: invalid kind "${value}"`);
}

export function documentFromModel(model: documentModels.Document): Document {
	return {
		path: model.path,
		projectAlias: model.project_alias,
		title: model.title || "Untitled",
		kind: parseKind(model.kind, model.path),
		blocks: [],
		tags: model.tags || [],
		created: parseTimestamp(model.created_at, "created_at", model.path),
		updated: parseTimestamp(model.updated_at, "updated_at", model.path),
		deletedAt: model.deleted_at || undefined,
		hasCode: model.has_code || false,
		hasImages: model.has_images || false,
		hasLinks: model.has_links || false,
	};
}

export function documentWithTagsFromModel(
	model: documentModels.DocumentWithTags | null,
): DocumentWithTags {
	if (!model) {
		throw new Error("Document model is null");
	}
	const file = model.File;
	const blocks = file?.blocks || [];
	const tags = model.Tags || [];
	const kind = parseKind(model.kind, model.path);

	let scene: ExcalidrawScene | undefined;
	if (file?.scene != null) {
		if (typeof file.scene === "string") {
			// Legacy files persisted the scene as a JSON-encoded string. A canvas whose
			// scene JSON won't parse must NOT open as a blank editable canvas: the next
			// autosave would overwrite the still-recoverable payload on disk. Propagate
			// a load error instead so the document surfaces the error/reload UI (which
			// forces hasChanges false and disables autosave) rather than silently
			// substituting an empty scene.
			try {
				scene = JSON.parse(file.scene) as ExcalidrawScene;
			} catch (err) {
				BackendLogger.error(`[document] failed to parse scene JSON for ${model.path}:`, err);
				throw new Error(
					`Failed to parse canvas scene for ${model.path}: ${
						err instanceof Error ? err.message : String(err)
					}`,
				);
			}
		} else {
			scene = file.scene as ExcalidrawScene;
		}
	}

	const assets = file?.assets as Record<string, string> | undefined;

	return {
		path: model.path,
		projectAlias: model.project_alias,
		title: model.title || "Untitled",
		kind,
		blocks: blocks as BlockNoteBlock[],
		scene,
		assets,
		tags: tags,
		created: parseTimestamp(model.created_at, "created_at", model.path),
		updated: parseTimestamp(model.updated_at, "updated_at", model.path),
		deletedAt: model.deleted_at || undefined,
		hasCode: model.has_code || false,
		hasImages: model.has_images || false,
		hasLinks: model.has_links || false,
		allTags: model.Tags || [],
	};
}

export function documentsFromModels(models: (documentModels.Document | null)[]): Document[] {
	return models.filter((m): m is documentModels.Document => m !== null).map(documentFromModel);
}

export function documentToSaveRequest(
	doc: Document,
	blocks?: BlockNoteBlock[],
	scene?: ExcalidrawScene,
	assets?: Record<string, string>,
): SaveDocumentRequest {
	return {
		path: doc.path || undefined,
		projectAlias: doc.projectAlias,
		title: doc.title,
		kind: doc.kind,
		blocks: blocks ?? doc.blocks,
		scene: scene ?? doc.scene,
		assets: assets ?? doc.assets,
		tags: doc.tags,
	};
}

// Frontend domain blocks serialize to the exact JSON the backend BlockNoteBlock
// model expects (Wails marshals them via SaveRequest.createFrom); this is the
// single audited cast at the save boundary so call sites never reach for it.
export function blocksToModel(blocks: BlockNoteBlock[]): documentModels.BlockNoteBlock[] {
	return blocks as unknown as documentModels.BlockNoteBlock[];
}
