export interface AssetInfo {
	hash: string;
	ext: string;
	bytes: number;
	mime: string;
	url: string;
}

export function toAssetInfo(
	model: { hash: string; ext: string; bytes: number; mime: string },
	projectAlias: string,
): AssetInfo {
	return {
		hash: model.hash,
		ext: model.ext,
		bytes: model.bytes,
		mime: model.mime,
		url: `/assets/${projectAlias}/${model.hash}${model.ext}`,
	};
}

export const FILES_DROPPED_EVENT = "yanta/files-dropped";

export interface DroppedFile {
	name: string;
	mime: string;
	dataURL: string;
}

export interface NativeFileDrop {
	x: number;
	y: number;
	files: DroppedFile[];
}

const isRecord = (value: unknown): value is Record<string, unknown> =>
	typeof value === "object" && value !== null;

function droppedFileFromEvent(value: unknown): DroppedFile {
	if (
		!isRecord(value) ||
		typeof value.name !== "string" ||
		typeof value.mime !== "string" ||
		typeof value.dataURL !== "string"
	) {
		throw new Error("Malformed dropped file payload");
	}
	return { name: value.name, mime: value.mime, dataURL: value.dataURL };
}

export function nativeFileDropFromEvent(data: unknown): NativeFileDrop {
	if (
		!isRecord(data) ||
		typeof data.x !== "number" ||
		typeof data.y !== "number" ||
		!Array.isArray(data.files)
	) {
		throw new Error("Malformed file drop payload");
	}
	return { x: data.x, y: data.y, files: data.files.map(droppedFileFromEvent) };
}
