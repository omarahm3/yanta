import type React from "react";
import { useMemo } from "react";
import {
	useEditorBlockSpecs,
	useEditorStyleSpecs,
} from "../editor/extensions/registry/editorExtensionRegistry";
import { blocksJsonToPreviewHTML } from "../editor/preview";
import { useNotification } from "../shared/hooks";
import { openExternalUrl } from "../shared/utils/openExternalUrl";
import "./preview.css";

interface DocumentPreviewProps {
	blocksJson: string;
}

/**
 * Read-only document preview for the finder. Delegates to the editor's headless
 * preview converter ({@link blocksJsonToPreviewHTML}) so this component never
 * imports the editor runtime directly — the block/style specs come from the
 * plugin registry hooks and are passed through as opaque, app-owned maps.
 */
export function DocumentPreview({ blocksJson }: DocumentPreviewProps) {
	const blockSpecs = useEditorBlockSpecs();
	const styleSpecs = useEditorStyleSpecs();
	const { error: notifyError } = useNotification();

	const html = useMemo(
		() => blocksJsonToPreviewHTML(blocksJson, blockSpecs, styleSpecs),
		[blocksJson, blockSpecs, styleSpecs],
	);

	const handleLinkActivate = (event: React.MouseEvent<HTMLDivElement>) => {
		if (!(event.target instanceof Element)) return;
		const href = event.target.closest("a[href]")?.getAttribute("href");
		if (!href) return;
		event.preventDefault();
		void openExternalUrl(href).then((result) => {
			if (!result.ok) notifyError("Couldn't open link in your default browser.");
		});
	};

	if (!html) {
		return <p className="px-4 py-3 text-sm text-text-dim">This document is empty.</p>;
	}

	return (
		<div
			className="gs-preview h-full overflow-y-auto px-4 py-3"
			onClick={handleLinkActivate}
			onAuxClick={handleLinkActivate}
			// biome-ignore lint/security/noDangerouslySetInnerHtml: unsafe URLs are stripped in blocksJsonToPreviewHTML and link clicks are routed through openExternalUrl
			dangerouslySetInnerHTML={{ __html: html }}
		/>
	);
}
