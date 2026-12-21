export type PageName =
	| "dashboard"
	| "document"
	| "projects"
	| "settings"
	| "search"
	| "test"
	| "journal";

export type NavigationState = Record<string, string | number | boolean | undefined>;

const PAGE_NAMES: ReadonlySet<string> = new Set<PageName>([
	"dashboard",
	"document",
	"projects",
	"settings",
	"search",
	"test",
	"journal",
]);

export function isKnownPage(value: string): value is PageName {
	return PAGE_NAMES.has(value) && (value !== "test" || import.meta.env.DEV);
}
