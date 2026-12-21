import type { ReactNode } from "react";

export function renderSnippet(snippet: string): ReactNode {
	const parts = snippet.split(/<mark>(.*?)<\/mark>/s);
	return (
		<div className="leading-snug text-text">
			{parts.map((part, i) => (i % 2 === 1 ? <mark key={i}>{part}</mark> : part))}
		</div>
	);
}
