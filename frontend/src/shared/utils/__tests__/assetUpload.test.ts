import { beforeEach, describe, expect, it, vi } from "vitest";
import * as AssetService from "../../../../bindings/yanta/internal/asset/service";
import { uploadFile } from "../assetUpload";

vi.mock("../../../../bindings/yanta/internal/asset/service", () => ({
	StartChunkedUpload: vi.fn(),
	UploadChunk: vi.fn(),
	FinalizeChunkedUpload: vi.fn(),
	AbortChunkedUpload: vi.fn(),
}));

const tenMegabyteFile = () =>
	new File([new Uint8Array(10 * 1024 * 1024)], "a.png", { type: "image/png" });

describe("uploadFile", () => {
	beforeEach(() => {
		vi.clearAllMocks();
		vi
			.mocked(AssetService.StartChunkedUpload)
			.mockResolvedValue({ uploadId: "u1" } as Awaited<
				ReturnType<typeof AssetService.StartChunkedUpload>
			>);
		vi
			.mocked(AssetService.UploadChunk)
			.mockResolvedValue({} as Awaited<ReturnType<typeof AssetService.UploadChunk>>);
		vi.mocked(AssetService.FinalizeChunkedUpload).mockResolvedValue({
			url: "/assets/x.png",
		} as Awaited<ReturnType<typeof AssetService.FinalizeChunkedUpload>>);
	});

	it("uploads a 10MB file in five ordered 2MB chunks", async () => {
		const url = await uploadFile(tenMegabyteFile(), "work");

		expect(url).toBe("/assets/x.png");
		expect(AssetService.StartChunkedUpload).toHaveBeenCalledWith(
			expect.objectContaining({ totalChunks: 5 }),
		);
		const indexes = vi.mocked(AssetService.UploadChunk).mock.calls.map(([req]) => req.chunkIndex);
		expect(indexes).toEqual([0, 1, 2, 3, 4]);
		expect(AssetService.FinalizeChunkedUpload).toHaveBeenCalledTimes(1);
		expect(AssetService.FinalizeChunkedUpload).toHaveBeenCalledWith("u1");
	});

	it("aborts the session when a chunk fails", async () => {
		vi
			.mocked(AssetService.UploadChunk)
			.mockResolvedValueOnce({} as Awaited<ReturnType<typeof AssetService.UploadChunk>>)
			.mockRejectedValueOnce(new Error("chunk failed"));

		await expect(uploadFile(tenMegabyteFile(), "work")).rejects.toThrow("chunk failed");
		expect(AssetService.AbortChunkedUpload).toHaveBeenCalledWith("u1");
	});
});
