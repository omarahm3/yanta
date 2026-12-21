// Aliased over @wailsio/runtime in vitest.config.ts. The real package starts a
// module-level window.setInterval on import that outlives jsdom teardown, so it
// must be unreachable from tests by any import path, not only mocked ones.
import { vi } from "vitest";

const createIdentity = (x: unknown) => x;

export const Call = {
	ByID: vi.fn(() => Promise.resolve({})),
	ByName: vi.fn(() => Promise.resolve({})),
};

export const CancellablePromise = Promise;

export const Create = {
	Any: createIdentity,
	Array: () => (arr: unknown) => arr,
	Map: () => (obj: unknown) => obj,
	Nullable: () => (val: unknown) => val,
	Struct: () => createIdentity,
};

export const Events = {
	On: vi.fn(() => () => {}),
	Emit: vi.fn(),
	Off: vi.fn(),
};

export const Browser = {
	OpenURL: vi.fn(() => Promise.resolve()),
};

export const System = {
	IsMac: vi.fn(() => false),
	IsWindows: vi.fn(() => true),
	IsLinux: vi.fn(() => false),
	Environment: vi.fn(() => Promise.resolve({ OS: "windows" })),
};
