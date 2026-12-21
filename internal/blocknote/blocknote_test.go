package blocknote

import (
	"encoding/json"
	"strings"
	"testing"

	"yanta/internal/blocktype"
)

func mustBlocks(t *testing.T, md string) []Block {
	t.Helper()
	blocks, err := MarkdownToBlocks(md)
	if err != nil {
		t.Fatalf("MarkdownToBlocks(%q): %v", md, err)
	}
	return blocks
}

// inlineOf unmarshals a block's Content into []Inline for assertions.
func inlineOf(t *testing.T, b Block) []Inline {
	t.Helper()
	items, err := decodeInline(b.Content)
	if err != nil {
		t.Fatalf("decode content of %s block: %v", b.Type, err)
	}
	return items
}

func TestMarkdownToBlocks_Types(t *testing.T) {
	md := strings.Join([]string{
		"# Heading one",
		"",
		"## Heading two",
		"",
		"A paragraph.",
		"",
		"- bullet a",
		"- bullet b",
		"",
		"1. num a",
		"2. num b",
		"",
		"- [ ] todo",
		"- [x] done",
		"",
		"> a quote",
		"",
		"```go",
		`fmt.Println("hi")`,
		"```",
	}, "\n")

	blocks := mustBlocks(t, md)

	want := []struct {
		typ  string
		text string
	}{
		{"heading", "Heading one"},
		{"heading", "Heading two"},
		{"paragraph", "A paragraph."},
		{"bulletListItem", "bullet a"},
		{"bulletListItem", "bullet b"},
		{"numberedListItem", "num a"},
		{"numberedListItem", "num b"},
		{"checkListItem", "todo"},
		{"checkListItem", "done"},
		{"quote", "a quote"},
		{"codeBlock", `fmt.Println("hi")`},
	}

	if len(blocks) != len(want) {
		t.Fatalf("got %d blocks, want %d: %+v", len(blocks), len(want), blocks)
	}
	for i, w := range want {
		if blocks[i].Type != w.typ {
			t.Errorf("block %d: type = %q, want %q", i, blocks[i].Type, w.typ)
		}
		if got := plainText(blocks[i].Content); got != w.text {
			t.Errorf("block %d (%s): text = %q, want %q", i, blocks[i].Type, got, w.text)
		}
		if blocks[i].ID == "" {
			t.Errorf("block %d (%s): empty ID", i, blocks[i].Type)
		}
	}

	// Prop checks.
	if lvl := propInt(blocks[0].Props, "level", 0); lvl != 1 {
		t.Errorf("heading one level = %d, want 1", lvl)
	}
	if lvl := propInt(blocks[1].Props, "level", 0); lvl != 2 {
		t.Errorf("heading two level = %d, want 2", lvl)
	}
	if propBool(blocks[7].Props, "checked", true) != false {
		t.Errorf("todo should be unchecked")
	}
	if propBool(blocks[8].Props, "checked", false) != true {
		t.Errorf("done should be checked")
	}
	if lang := propString(blocks[10].Props, "language", ""); lang != "go" {
		t.Errorf("code block language = %q, want go", lang)
	}
}

func TestInlineStyles_Parse(t *testing.T) {
	blocks := mustBlocks(t, "**bold** _italic_ `code` ~~strike~~ [text](https://ex.com)")
	if len(blocks) != 1 || blocks[0].Type != "paragraph" {
		t.Fatalf("expected 1 paragraph, got %+v", blocks)
	}
	items := inlineOf(t, blocks[0])

	// Find the styled text nodes and the link.
	var sawBold, sawItalic, sawCode, sawStrike, sawLink bool
	for _, it := range items {
		switch {
		case it.Type == "link":
			sawLink = true
			if it.Href != "https://ex.com" {
				t.Errorf("link href = %q", it.Href)
			}
			if got := inlineToMarkdown(it.Content); got != "text" {
				t.Errorf("link text = %q, want text", got)
			}
		case boolFrom(it.Styles, "bold") && it.Text == "bold":
			sawBold = true
		case boolFrom(it.Styles, "italic") && it.Text == "italic":
			sawItalic = true
		case boolFrom(it.Styles, "code") && it.Text == "code":
			sawCode = true
		case boolFrom(it.Styles, "strike") && it.Text == "strike":
			sawStrike = true
		}
	}
	if !sawBold || !sawItalic || !sawCode || !sawStrike || !sawLink {
		t.Errorf("missing styles: bold=%v italic=%v code=%v strike=%v link=%v\nitems=%+v",
			sawBold, sawItalic, sawCode, sawStrike, sawLink, items)
	}
}

func TestNestedStyle(t *testing.T) {
	// bold wrapping italic: both styles should land on the inner text node.
	blocks := mustBlocks(t, "**bold _and italic_**")
	items := inlineOf(t, blocks[0])
	var found bool
	for _, it := range items {
		if it.Text == "and italic" && boolFrom(it.Styles, "bold") && boolFrom(it.Styles, "italic") {
			found = true
		}
	}
	if !found {
		t.Errorf("expected a node with both bold+italic, got %+v", items)
	}
}

func TestStylesSerializeAsObjectNotNull(t *testing.T) {
	// BlockNote requires styles to be an object, never null.
	blocks := mustBlocks(t, "plain text")
	data, err := json.Marshal(blocks)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(data), `"styles":null`) {
		t.Errorf("styles serialized as null; want {}:\n%s", data)
	}
	if !strings.Contains(string(data), `"styles":{}`) {
		t.Errorf("expected an empty styles object:\n%s", data)
	}
}

func TestEmptyInput(t *testing.T) {
	blocks := mustBlocks(t, "")
	if blocks == nil {
		t.Fatal("MarkdownToBlocks(\"\") returned nil; want non-nil empty slice")
	}
	if len(blocks) != 0 {
		t.Errorf("got %d blocks, want 0", len(blocks))
	}
	data, _ := json.Marshal(blocks)
	if string(data) != "[]" {
		t.Errorf("empty blocks marshaled to %q, want []", data)
	}
}

func TestBlocksToMarkdown_Basic(t *testing.T) {
	md := BlocksToMarkdown(mustBlocks(t, "# Title\n\nHello **world**"))
	for _, want := range []string{"# Title", "Hello **world**"} {
		if !strings.Contains(md, want) {
			t.Errorf("output missing %q:\n%s", want, md)
		}
	}
}

// TestRoundTripStable verifies the codec is a fixed point: converting Markdown
// to blocks and back yields output that is stable under a second pass.
func TestRoundTripStable(t *testing.T) {
	md := strings.Join([]string{
		"# Title",
		"",
		"A paragraph with **bold**, _italic_, **bold _and italic_**, `code`, and a [link](https://example.com).",
		"",
		"## Subheading",
		"",
		"- first",
		"- second",
		"",
		"1. one",
		"2. two",
		"",
		"- [ ] todo",
		"- [x] done",
		"",
		"> a quote",
		"",
		"```go",
		`fmt.Println("hi")`,
		"```",
	}, "\n")

	r1 := BlocksToMarkdown(mustBlocks(t, md))
	r2 := BlocksToMarkdown(mustBlocks(t, r1))

	if r1 != r2 {
		t.Errorf("round-trip not stable:\n--- r1 ---\n%s\n--- r2 ---\n%s", r1, r2)
	}

	for _, want := range []string{
		"# Title",
		"## Subheading",
		"**bold**", "*italic*", "`code`", "[link](https://example.com)",
		"- first", "1. one", "2. two",
		"- [ ] todo", "- [x] done",
		"> a quote",
		"```go", `fmt.Println("hi")`,
	} {
		if !strings.Contains(r1, want) {
			t.Errorf("round-trip output missing %q:\n%s", want, r1)
		}
	}
}

// TestBridgeShape confirms []Block marshals to JSON that unmarshals cleanly into
// a struct with document.BlockNoteBlock's exact shape (the MCP bridge relies on
// this).
func TestBridgeShape(t *testing.T) {
	type docBlock struct {
		ID       string          `json:"id"`
		Type     string          `json:"type"`
		Props    map[string]any  `json:"props,omitempty"`
		Content  json.RawMessage `json:"content,omitempty"`
		Children []docBlock      `json:"children,omitempty"`
	}

	blocks := mustBlocks(t, "# H\n\ntext with `code`")
	data, err := json.Marshal(blocks)
	if err != nil {
		t.Fatal(err)
	}
	var got []docBlock
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatalf("bridge unmarshal failed: %v", err)
	}
	if len(got) != len(blocks) {
		t.Fatalf("bridge length mismatch: %d vs %d", len(got), len(blocks))
	}
	for i := range got {
		if got[i].Type != blocks[i].Type || got[i].ID != blocks[i].ID {
			t.Errorf("bridge block %d mismatch: %+v vs %+v", i, got[i], blocks[i])
		}
	}
}

// P1.10: indented list items nest under their parent and round-trip.
func TestMarkdownToBlocksNestsIndentedLists(t *testing.T) {
	blocks := mustBlocks(t, "- parent\n  - child\n    - grandchild\n- sibling")

	if len(blocks) != 2 {
		t.Fatalf("expected 2 top-level blocks, got %d", len(blocks))
	}
	if blocks[0].Type != "bulletListItem" || len(blocks[0].Children) != 1 {
		t.Fatalf("parent should have 1 child, got type=%s children=%d", blocks[0].Type, len(blocks[0].Children))
	}
	child := blocks[0].Children[0]
	if child.Type != "bulletListItem" || len(child.Children) != 1 {
		t.Fatalf("child should have 1 grandchild, got children=%d", len(child.Children))
	}
	if blocks[1].Type != "bulletListItem" || len(blocks[1].Children) != 0 {
		t.Fatalf("sibling should be a flat top-level item")
	}

	md := BlocksToMarkdown(blocks)
	if !strings.Contains(md, "  - child") || !strings.Contains(md, "    - grandchild") {
		t.Errorf("round-trip lost nesting indentation:\n%s", md)
	}
}

// A blank-line paragraph between two lists resets nesting.
func TestMarkdownToBlocksParagraphResetsList(t *testing.T) {
	blocks := mustBlocks(t, "- a\n\nbreak\n\n- b")
	if len(blocks) != 3 {
		t.Fatalf("expected 3 top-level blocks, got %d", len(blocks))
	}
	for _, i := range []int{0, 2} {
		if len(blocks[i].Children) != 0 {
			t.Errorf("block %d should have no children", i)
		}
	}
}

func TestParseInline_Adversarial(t *testing.T) {
	cases := []struct {
		name    string
		md      string
		wantErr string
		check   func(t *testing.T, items []Inline)
	}{
		{name: "intraword underscores stay literal", md: "call my_func_name now", check: func(t *testing.T, items []Inline) {
			if len(items) != 1 || items[0].Text != "call my_func_name now" || boolFrom(items[0].Styles, "italic") {
				t.Errorf("got %+v, want one plain text run", items)
			}
		}},
		{name: "standalone underscores italicize", md: "_ital_", check: func(t *testing.T, items []Inline) {
			if len(items) != 1 || items[0].Text != "ital" || !boolFrom(items[0].Styles, "italic") {
				t.Errorf("got %+v, want italic ital", items)
			}
		}},
		{name: "javascript scheme rejected", md: "[x](javascript:alert(1))", wantErr: "javascript"},
		{name: "file scheme rejected", md: "[a](file:///etc/passwd)", wantErr: "file"},
		{name: "balanced parens in href", md: "[a](https://x/(y))", check: func(t *testing.T, items []Inline) {
			if len(items) != 1 || items[0].Type != "link" || items[0].Href != "https://x/(y)" {
				t.Errorf("got %+v, want link to https://x/(y)", items)
			}
		}},
		{name: "mailto allowed", md: "[m](mailto:a@b.c)", check: func(t *testing.T, items []Inline) {
			if len(items) != 1 || items[0].Href != "mailto:a@b.c" {
				t.Errorf("got %+v, want mailto link", items)
			}
		}},
		{name: "relative path allowed", md: "[r](/assets/@w/x.png)", check: func(t *testing.T, items []Inline) {
			if len(items) != 1 || items[0].Href != "/assets/@w/x.png" {
				t.Errorf("got %+v, want relative link", items)
			}
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			blocks, err := MarkdownToBlocks(tc.md)
			if tc.wantErr != "" {
				if err == nil || !strings.Contains(err.Error(), tc.wantErr) {
					t.Fatalf("err = %v, want one naming %q", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(blocks) != 1 {
				t.Fatalf("got %d blocks, want 1", len(blocks))
			}
			tc.check(t, inlineOf(t, blocks[0]))
		})
	}
}

func TestRoundTrip_IntrawordItalic(t *testing.T) {
	in := []Block{{Type: "paragraph", Content: marshalInline([]Inline{
		{Type: "text", Text: "foo", Styles: map[string]any{}},
		{Type: "text", Text: "bar", Styles: map[string]any{"italic": true}},
		{Type: "text", Text: "baz", Styles: map[string]any{}},
	})}}
	items := inlineOf(t, mustBlocks(t, BlocksToMarkdown(in))[0])
	if len(items) != 3 || items[1].Text != "bar" || !boolFrom(items[1].Styles, "italic") {
		t.Errorf("intraword italic lost on round trip: %+v", items)
	}
}

func TestRoundTrip_Image(t *testing.T) {
	in := []Block{{Type: blocktype.Image, Props: map[string]any{"url": "/assets/@w/abc.png", "caption": "cap"}}}
	out := mustBlocks(t, BlocksToMarkdown(in))
	if len(out) != 1 || out[0].Type != blocktype.Image {
		t.Fatalf("got %+v, want one image block", out)
	}
	if out[0].Props["url"] != "/assets/@w/abc.png" || out[0].Props["caption"] != "cap" {
		t.Errorf("image props = %+v", out[0].Props)
	}

	if _, err := MarkdownToBlocks("![x](javascript:alert(1))"); err == nil || !strings.Contains(err.Error(), "javascript") {
		t.Errorf("err = %v, want disallowed scheme error", err)
	}
}
