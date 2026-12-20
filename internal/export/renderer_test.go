package export

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"os"
	"path/filepath"
	"testing"

	"yanta/internal/asset"
	"yanta/internal/document"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupRendererTest(t *testing.T) (*Renderer, *PDF, *mockVaultProvider) {
	pdf, err := NewPDF(PDFConfig{Title: "Test"})
	require.NoError(t, err)

	tmpDir := t.TempDir()
	vault := &mockVaultProvider{
		rootPath:   tmpDir,
		assetsPath: filepath.Join(tmpDir, "assets", "@test"),
	}

	renderer := NewRenderer(pdf, vault, "@test")
	return renderer, pdf, vault
}

func TestNewRenderer(t *testing.T) {
	pdf, err := NewPDF(PDFConfig{Title: "Test"})
	require.NoError(t, err)

	vault := &mockVaultProvider{rootPath: t.TempDir()}
	renderer := NewRenderer(pdf, vault, "@test")

	require.NotNil(t, renderer)
	assert.Equal(t, pdf, renderer.pdf)
	assert.Equal(t, vault, renderer.vault)
	assert.Equal(t, "@test", renderer.projectAlias)
}

func TestRenderer_RenderBlock_Heading(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "h1",
		Type: "heading",
		Props: map[string]any{
			"level": float64(2),
		},
		Content: mustMarshalContent([]document.BlockNoteContent{
			{Type: "text", Text: "Test Heading"},
		}),
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_Paragraph(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "p1",
		Type: "paragraph",
		Content: mustMarshalContent([]document.BlockNoteContent{
			{Type: "text", Text: "Test paragraph content."},
		}),
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_CodeBlock(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "code1",
		Type: "codeBlock",
		Props: map[string]any{
			"language": "go",
		},
		Content: mustMarshalContent([]document.BlockNoteContent{
			{Type: "text", Text: "func main() {}"},
		}),
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_BulletListItem(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "bullet1",
		Type: "bulletListItem",
		Content: mustMarshalContent([]document.BlockNoteContent{
			{Type: "text", Text: "Bullet point"},
		}),
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_NumberedListItem(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	numbered := func(id, text string) document.BlockNoteBlock {
		return document.BlockNoteBlock{
			ID:      id,
			Type:    "numberedListItem",
			Content: mustMarshalContent([]document.BlockNoteContent{{Type: "text", Text: text}}),
		}
	}

	err := renderer.RenderBlocks([]document.BlockNoteBlock{
		numbered("num1", "First item"),
		numbered("num2", "Second item"),
	})
	require.NoError(t, err)
}

func TestRenderer_NumberedListNumbering(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	numbered := func(id, text string) document.BlockNoteBlock {
		return document.BlockNoteBlock{
			ID:      id,
			Type:    "numberedListItem",
			Content: mustMarshalContent([]document.BlockNoteContent{{Type: "text", Text: text}}),
		}
	}
	para := document.BlockNoteBlock{
		ID:      "p",
		Type:    "paragraph",
		Content: mustMarshalContent([]document.BlockNoteContent{{Type: "text", Text: "break"}}),
	}

	// numbering restarts at 1 after a non-numbered block breaks the run,
	// and nested numbered children number independently of their parent run.
	blocks := []document.BlockNoteBlock{
		numbered("a1", "one"),
		numbered("a2", "two"),
		para,
		func() document.BlockNoteBlock {
			b := numbered("b1", "one again")
			b.Children = []document.BlockNoteBlock{numbered("c1", "nested one")}
			return b
		}(),
	}

	require.NoError(t, renderer.RenderBlocks(blocks))
}

func TestRenderer_RenderBlock_CheckListItem(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	tests := []struct {
		name    string
		checked bool
	}{
		{"unchecked", false},
		{"checked", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			block := document.BlockNoteBlock{
				ID:   "check1",
				Type: "checkListItem",
				Props: map[string]any{
					"checked": tt.checked,
				},
				Content: mustMarshalContent([]document.BlockNoteContent{
					{Type: "text", Text: "Checklist item"},
				}),
			}

			err := renderer.RenderBlock(block)
			require.NoError(t, err)
		})
	}
}

func TestRenderer_RenderBlock_CheckListItem_EmptyProps(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:      "check1",
		Type:    "checkListItem",
		Props:   nil,
		Content: mustMarshalContent([]document.BlockNoteContent{{Type: "text", Text: "Item"}}),
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_Quote(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "quote1",
		Type: "quote",
		Content: mustMarshalContent([]document.BlockNoteContent{
			{Type: "text", Text: "This is a quote"},
		}),
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_Image(t *testing.T) {
	renderer, _, vault := setupRendererTest(t)
	hash := writeTestAsset(t, vault, testPNG(t), ".png")

	block := document.BlockNoteBlock{
		ID:   "img1",
		Type: "image",
		Props: map[string]any{
			"url":     "/assets/@test/" + hash + ".png",
			"caption": "Test Image",
		},
	}

	require.NoError(t, renderer.RenderBlock(block))
}

func TestRenderer_RenderBlock_Image_EmptyProps(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:    "img1",
		Type:  "image",
		Props: nil,
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_Image_NoURL(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "img1",
		Type: "image",
		Props: map[string]any{
			"caption": "Image without URL",
		},
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_Image_InvalidURL(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "img1",
		Type: "image",
		Props: map[string]any{
			"url": "invalid-url",
		},
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err) // Should not error, just skip the image
}

func TestRenderer_RenderBlock_Image_NotFound(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "img1",
		Type: "image",
		Props: map[string]any{
			"url": "/assets/@test/nonexistent.png",
		},
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err) // Should not error, just skip the image
}

func TestRenderer_RenderBlock_File(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "file1",
		Type: "file",
		Props: map[string]any{
			"url":  "/uploads/document.pdf",
			"name": "Document.pdf",
		},
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_File_NoName(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "file1",
		Type: "file",
		Props: map[string]any{
			"url": "/uploads/document.pdf",
		},
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_File_EmptyProps(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:    "file1",
		Type:  "file",
		Props: nil,
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_File_NoURL(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "file1",
		Type: "file",
		Props: map[string]any{
			"name": "Document.pdf",
		},
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_Table(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	tableData := map[string]any{
		"type": "table",
		"rows": []map[string]any{
			{
				"cells": []map[string]any{
					{
						"type": "tableCell",
						"content": []map[string]any{
							{"type": "text", "text": "Header 1"},
						},
					},
					{
						"type": "tableCell",
						"content": []map[string]any{
							{"type": "text", "text": "Header 2"},
						},
					},
				},
			},
			{
				"cells": []map[string]any{
					{
						"type": "tableCell",
						"content": []map[string]any{
							{"type": "text", "text": "Cell 1"},
						},
					},
					{
						"type": "tableCell",
						"content": []map[string]any{
							{"type": "text", "text": "Cell 2"},
						},
					},
				},
			},
		},
	}

	content, err := json.Marshal(tableData)
	require.NoError(t, err)

	block := document.BlockNoteBlock{
		ID:      "table1",
		Type:    "table",
		Content: content,
	}

	err = renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_Table_Empty(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:      "table1",
		Type:    "table",
		Content: json.RawMessage(`{"type":"table","rows":[]}`),
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_RenderBlock_Table_InvalidJSON(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:      "table1",
		Type:    "table",
		Content: json.RawMessage(`invalid json`),
	}

	err := renderer.RenderBlock(block)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unmarshaling table content")
}

func TestRenderer_RenderBlock_UnknownType(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "unknown1",
		Type: "unknownBlockType",
		Content: mustMarshalContent([]document.BlockNoteContent{
			{Type: "text", Text: "Unknown block content"},
		}),
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err) // Should handle unknown types gracefully
}

func TestRenderer_RenderBlock_WithChildren(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "parent",
		Type: "paragraph",
		Content: mustMarshalContent([]document.BlockNoteContent{
			{Type: "text", Text: "Parent paragraph"},
		}),
		Children: []document.BlockNoteBlock{
			{
				ID:   "child1",
				Type: "paragraph",
				Content: mustMarshalContent([]document.BlockNoteContent{
					{Type: "text", Text: "Child paragraph"},
				}),
			},
		},
	}

	err := renderer.RenderBlock(block)
	require.NoError(t, err)
}

func TestRenderer_ExtractTextFromContent(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	tests := []struct {
		name     string
		content  []document.BlockNoteContent
		expected string
	}{
		{
			name: "plain text",
			content: []document.BlockNoteContent{
				{Type: "text", Text: "Hello World"},
			},
			expected: "Hello World",
		},
		{
			name: "bold text",
			content: []document.BlockNoteContent{
				{Type: "text", Text: "Bold Text", Styles: map[string]any{"bold": true}},
			},
			expected: "**Bold Text**",
		},
		{
			name: "italic text",
			content: []document.BlockNoteContent{
				{Type: "text", Text: "Italic Text", Styles: map[string]any{"italic": true}},
			},
			expected: "_Italic Text_",
		},
		{
			name: "code text",
			content: []document.BlockNoteContent{
				{Type: "text", Text: "code", Styles: map[string]any{"code": true}},
			},
			expected: "`code`",
		},
		{
			name: "strikethrough text",
			content: []document.BlockNoteContent{
				{Type: "text", Text: "gone", Styles: map[string]any{"strike": true}},
			},
			expected: "~~gone~~",
		},
		{
			name: "link with content",
			content: []document.BlockNoteContent{
				{
					Type: "link",
					Href: "https://example.com",
					Content: []document.BlockNoteContent{
						{Type: "text", Text: "Example Link"},
					},
				},
			},
			expected: "Example Link",
		},
		{
			name: "link without content",
			content: []document.BlockNoteContent{
				{Type: "link", Href: "https://example.com"},
			},
			expected: "https://example.com",
		},
		{
			name: "multiple items",
			content: []document.BlockNoteContent{
				{Type: "text", Text: "Hello "},
				{Type: "text", Text: "World", Styles: map[string]any{"bold": true}},
			},
			expected: "Hello **World**",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			result := renderer.extractTextFromContentSlice(tt.content)
			assert.Equal(t, tt.expected, result)
		})
	}
}

func TestRenderer_ExtractTextFromContent_EmptyText(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	content := []document.BlockNoteContent{
		{Type: "text", Text: ""},
	}

	result := renderer.extractTextFromContentSlice(content)
	assert.Equal(t, "", result)
}

func TestRenderer_ExtractTextFromBlock(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	block := document.BlockNoteBlock{
		ID:   "test",
		Type: "paragraph",
		Content: mustMarshalContent([]document.BlockNoteContent{
			{Type: "text", Text: "Test text"},
		}),
	}

	result := renderer.extractTextFromBlock(block)
	assert.Equal(t, "Test text", result)
}

func testPNG(t *testing.T) []byte {
	t.Helper()
	var buf bytes.Buffer
	require.NoError(t, png.Encode(&buf, image.NewRGBA(image.Rect(0, 0, 1, 1))))
	return buf.Bytes()
}

func writeTestAsset(t *testing.T, vault *mockVaultProvider, data []byte, ext string) string {
	t.Helper()
	dir := vault.AssetsPath("@test")
	require.NoError(t, os.MkdirAll(dir, 0755))
	hash := asset.ComputeHash(data)
	require.NoError(t, os.WriteFile(filepath.Join(dir, hash+ext), data, 0644))
	return hash
}

func TestRenderer_ReadImage(t *testing.T) {
	renderer, _, vault := setupRendererTest(t)
	data := testPNG(t)
	hash := writeTestAsset(t, vault, data, ".png")

	tampered := []byte("not the original bytes")
	tamperedHash := asset.ComputeHash([]byte("original bytes"))
	require.NoError(t, os.WriteFile(filepath.Join(vault.AssetsPath("@test"), tamperedHash+".png"), tampered, 0644))

	gotHash, gotExt, gotData, err := renderer.readImage("/assets/@test/" + hash + ".png")
	require.NoError(t, err)
	assert.Equal(t, hash, gotHash)
	assert.Equal(t, ".png", gotExt)
	assert.Equal(t, data, gotData)

	for name, url := range map[string]string{
		"backslash traversal filename": `/assets/@test/..\..\secret.png`,
		"traversal alias":              `/assets/@x\..\..\/` + hash + ".png",
		"empty alias":                  "/assets//" + hash + ".png",
		"no assets prefix":             "/images/x.png",
		"hash mismatch":                "/assets/@test/" + tamperedHash + ".png",
	} {
		t.Run(name, func(t *testing.T) {
			_, _, _, err := renderer.readImage(url)
			assert.Error(t, err)
		})
	}
}

func TestRenderer_RenderBlock_EmptyContent(t *testing.T) {
	renderer, _, _ := setupRendererTest(t)

	tests := []struct {
		name      string
		blockType string
	}{
		{"heading", "heading"},
		{"paragraph", "paragraph"},
		{"codeBlock", "codeBlock"},
		{"bulletListItem", "bulletListItem"},
		{"numberedListItem", "numberedListItem"},
		{"checkListItem", "checkListItem"},
		{"quote", "quote"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			block := document.BlockNoteBlock{
				ID:      "test",
				Type:    tt.blockType,
				Content: mustMarshalContent([]document.BlockNoteContent{}),
			}

			err := renderer.RenderBlock(block)
			require.NoError(t, err)
		})
	}
}

func TestRenderer_ExportSurvivesWebpAndUnicode(t *testing.T) {
	renderer, pdf, vault := setupRendererTest(t)
	hash := writeTestAsset(t, vault, []byte("RIFF\x00\x00\x00\x00WEBPVP8 "), ".webp")

	blocks := []document.BlockNoteBlock{
		{
			ID:    "img",
			Type:  "image",
			Props: map[string]any{"url": "/assets/@test/" + hash + ".webp"},
		},
		{
			ID:      "p",
			Type:    "paragraph",
			Content: mustMarshalContent([]document.BlockNoteContent{{Type: "text", Text: "héllo 日本語 ☐"}}),
		},
	}
	require.NoError(t, renderer.RenderBlocks(blocks))

	pdf.GetFpdf().SetCompression(false)
	out := filepath.Join(t.TempDir(), "out.pdf")
	require.NoError(t, pdf.SaveToFile(out))

	raw, err := os.ReadFile(out)
	require.NoError(t, err)
	require.NotEmpty(t, raw)
	assert.True(t, bytes.Contains(raw, []byte{0x00, 'h', 0x00, 0xE9}), "expected UTF-16BE 'hé' in the PDF")
	assert.True(t, bytes.Contains(raw, []byte{0x26, 0x10}), "expected UTF-16BE ☐ in the PDF")
}
