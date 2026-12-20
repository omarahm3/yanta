// Public API for document domain

export {
	DocumentCountProvider,
	DocumentProvider,
	useDocumentContext,
	useDocumentCount,
} from "./context";
export type {
	DocumentControllerOptions,
	DocumentControllerResult,
} from "./hooks/useDocumentController";
export { useDocumentController } from "./hooks/useDocumentController";
