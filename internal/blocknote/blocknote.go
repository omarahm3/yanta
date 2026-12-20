// Package blocknote converts between Markdown and Yanta's BlockNote document
// block model.
//
// It exists as a standalone package (rather than living in internal/document)
// so it stays free of the Wails/GTK4 build chain and can be unit-tested
// headlessly. Its Block and Inline types mirror document.BlockNoteBlock and
// document.BlockNoteContent field-for-field and tag-for-tag, so a []Block
// marshals to JSON that unmarshals losslessly into []document.BlockNoteBlock
// (and vice-versa). The MCP layer bridges the two with a single json round-trip.
//
// The conversion targets the block types Yanta actually renders (see
// internal/export/renderer.go): heading, paragraph, codeBlock, bulletListItem,
// numberedListItem, checkListItem, quote, image, file, table; and the inline
// styles bold, italic, code, strike plus links. It is intentionally a pragmatic
// subset aimed at agent-authored content, not a full CommonMark implementation.
// Notably: multi-line paragraphs are joined with a single space (Markdown
// soft-break semantics), and a line that is exactly ![caption](url) becomes an
// image block, so images round-trip; file blocks come back as plain links.
package blocknote

import (
	"encoding/json"
	"fmt"
	"net/url"
	"regexp"
	"strings"
	"unicode"
	"unicode/utf8"

	"yanta/internal/blocktype"

	"github.com/google/uuid"
)

// Block mirrors document.BlockNoteBlock's JSON shape.
type Block struct {
	ID       string          `json:"id"`
	Type     string          `json:"type"`
	Props    map[string]any  `json:"props,omitempty"`
	Content  json.RawMessage `json:"content,omitempty"`
	Children []Block         `json:"children,omitempty"`
}

// Inline mirrors document.BlockNoteContent's JSON shape. Styles has no
// omitempty on purpose: BlockNote expects an object ({}), never null.
type Inline struct {
	Type    string         `json:"type"`
	Text    string         `json:"text,omitempty"`
	Styles  map[string]any `json:"styles"`
	Href    string         `json:"href,omitempty"`
	Content []Inline       `json:"content,omitempty"`
}

var (
	headingRe  = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	checkRe    = regexp.MustCompile(`^[-*]\s+\[([ xX])\]\s+(.*)$`)
	bulletRe   = regexp.MustCompile(`^[-*]\s+(.*)$`)
	numRe      = regexp.MustCompile(`^(\d+)\.\s+(.*)$`)
	thematicRe = regexp.MustCompile(`^(-{3,}|\*{3,}|_{3,})$`)
	tableSepRe = regexp.MustCompile(`^\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)+\|?$`)
	imageRe    = regexp.MustCompile(`^!\[([^\]]*)\]\((\S+)\)$`)
)

// mdNode is a scratch tree node used while parsing so nested list items can be
// attached to their parent before the whole tree is flattened to []Block.
type mdNode struct {
	block    Block
	children []*mdNode
}

func flattenNodes(nodes []*mdNode) []Block {
	out := make([]Block, 0, len(nodes))
	for _, n := range nodes {
		b := n.block
		if len(n.children) > 0 {
			b.Children = flattenNodes(n.children)
		}
		out = append(out, b)
	}
	return out
}

func leadingIndent(line string) int {
	return len(line) - len(strings.TrimLeft(line, " \t"))
}

// MarkdownToBlocks parses Markdown into BlockNote blocks. It always returns a
// non-nil slice (empty for empty input) so it satisfies BlockNote's "blocks
// cannot be nil" invariant when marshaled into a document. Indented list items
// are nested under their parent list item; a blank-line-separated paragraph (or
// any non-list block) resets the current list nesting. It fails on a link whose
// URL scheme is not allowed (see checkHref).
func MarkdownToBlocks(md string) ([]Block, error) {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	roots := []*mdNode{}

	var firstErr error
	keep := func(b Block, err error) Block {
		if err != nil && firstErr == nil {
			firstErr = err
		}
		return b
	}

	type frame struct {
		indent int
		node   *mdNode
	}
	var stack []frame

	var para []string
	flushPara := func() {
		if len(para) == 0 {
			return
		}
		roots = append(roots, &mdNode{block: keep(inlineBlock(blocktype.Paragraph, nil, strings.Join(para, " ")))})
		para = nil
		stack = stack[:0] // a paragraph separates lists
	}

	addRoot := func(b Block) {
		flushPara()
		stack = stack[:0]
		roots = append(roots, &mdNode{block: b})
	}

	addListItem := func(indent int, b Block) {
		flushPara()
		n := &mdNode{block: b}
		for len(stack) > 0 && stack[len(stack)-1].indent >= indent {
			stack = stack[:len(stack)-1]
		}
		if len(stack) > 0 {
			parent := stack[len(stack)-1].node
			parent.children = append(parent.children, n)
		} else {
			roots = append(roots, n)
		}
		stack = append(stack, frame{indent: indent, node: n})
	}

	for i := 0; i < len(lines); {
		indent := leadingIndent(lines[i])
		line := strings.TrimSpace(lines[i])

		switch {
		case strings.HasPrefix(line, "```"):
			lang := strings.TrimSpace(line[3:])
			i++
			var code []string
			for i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```") {
				code = append(code, lines[i])
				i++
			}
			if i < len(lines) { // consume closing fence
				i++
			}
			addRoot(codeBlock(lang, strings.Join(code, "\n")))

		case line == "":
			flushPara()
			i++

		case headingRe.MatchString(line):
			m := headingRe.FindStringSubmatch(line)
			level := len(m[1])
			if level > 3 { // BlockNote headings support levels 1-3
				level = 3
			}
			addRoot(keep(inlineBlock(blocktype.Heading, map[string]any{"level": level}, m[2])))
			i++

		case thematicRe.MatchString(line):
			addRoot(dividerBlock())
			i++

		case isTableStart(lines, i):
			rows := [][]string{splitTableRow(line)}
			i += 2 // consume header row and delimiter row
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if t == "" || !strings.Contains(t, "|") {
					break
				}
				rows = append(rows, splitTableRow(t))
				i++
			}
			addRoot(keep(tableBlock(rows)))

		case strings.HasPrefix(line, ">"):
			flushPara()
			stack = stack[:0]
			var q []string
			for i < len(lines) {
				t := strings.TrimSpace(lines[i])
				if !strings.HasPrefix(t, ">") {
					break
				}
				q = append(q, strings.TrimSpace(strings.TrimPrefix(t, ">")))
				i++
			}
			roots = append(roots, &mdNode{block: keep(inlineBlock(blocktype.Quote, nil, strings.Join(q, " ")))})

		case checkRe.MatchString(line): // must precede bulletRe
			m := checkRe.FindStringSubmatch(line)
			checked := m[1] == "x" || m[1] == "X"
			addListItem(indent, keep(inlineBlock(blocktype.CheckListItem, map[string]any{"checked": checked}, m[2])))
			i++

		case bulletRe.MatchString(line):
			m := bulletRe.FindStringSubmatch(line)
			addListItem(indent, keep(inlineBlock(blocktype.BulletListItem, nil, m[1])))
			i++

		case numRe.MatchString(line):
			m := numRe.FindStringSubmatch(line)
			addListItem(indent, keep(inlineBlock(blocktype.NumberedListItem, nil, m[2])))
			i++

		case imageRe.MatchString(line):
			m := imageRe.FindStringSubmatch(line)
			addRoot(keep(Block{
				ID:    uuid.NewString(),
				Type:  blocktype.Image,
				Props: map[string]any{"url": m[2], "caption": m[1]},
			}, checkHref(m[2])))
			i++

		default:
			para = append(para, line)
			i++
		}
	}
	flushPara()
	if firstErr != nil {
		return nil, firstErr
	}
	return flattenNodes(roots), nil
}

// BlocksToMarkdown renders BlockNote blocks back to Markdown.
func BlocksToMarkdown(blocks []Block) string {
	var b strings.Builder
	renderBlocks(&b, blocks, 0)
	return strings.TrimRight(b.String(), "\n")
}

func renderBlocks(b *strings.Builder, blocks []Block, depth int) {
	indent := strings.Repeat("  ", depth)
	num := 0
	for _, blk := range blocks {
		if blk.Type != blocktype.NumberedListItem {
			num = 0
		}
		switch blk.Type {
		case blocktype.Heading:
			level := propInt(blk.Props, "level", 1)
			if level < 1 {
				level = 1
			} else if level > 3 {
				level = 3
			}
			fmt.Fprintf(b, "%s%s %s\n\n", indent, strings.Repeat("#", level), renderInline(blk.Content))
		case blocktype.Paragraph:
			if t := renderInline(blk.Content); t != "" {
				fmt.Fprintf(b, "%s%s\n\n", indent, t)
			}
		case blocktype.CodeBlock:
			fmt.Fprintf(b, "%s```%s\n%s\n```\n\n", indent, propString(blk.Props, "language", ""), plainText(blk.Content))
		case blocktype.BulletListItem:
			fmt.Fprintf(b, "%s- %s\n", indent, renderInline(blk.Content))
		case blocktype.NumberedListItem:
			num++
			fmt.Fprintf(b, "%s%d. %s\n", indent, num, renderInline(blk.Content))
		case blocktype.CheckListItem:
			mark := " "
			if propBool(blk.Props, "checked", false) {
				mark = "x"
			}
			fmt.Fprintf(b, "%s- [%s] %s\n", indent, mark, renderInline(blk.Content))
		case blocktype.Quote:
			fmt.Fprintf(b, "%s> %s\n\n", indent, renderInline(blk.Content))
		case blocktype.Image:
			fmt.Fprintf(b, "%s![%s](%s)\n\n", indent, propString(blk.Props, "caption", ""), propString(blk.Props, "url", ""))
		case blocktype.File:
			url := propString(blk.Props, "url", "")
			fmt.Fprintf(b, "%s[%s](%s)\n\n", indent, propString(blk.Props, "name", url), url)
		case blocktype.Table:
			renderTable(b, indent, blk.Content)
		case blocktype.Divider:
			fmt.Fprintf(b, "%s---\n\n", indent)
		default:
			if t := renderInline(blk.Content); t != "" {
				fmt.Fprintf(b, "%s%s\n\n", indent, t)
			}
		}
		if len(blk.Children) > 0 {
			renderBlocks(b, blk.Children, depth+1)
		}
	}
}

// --- block builders ---

func inlineBlock(typ string, props map[string]any, text string) (Block, error) {
	items, err := parseInline(text)
	if err != nil {
		return Block{}, err
	}
	return Block{
		ID:      uuid.NewString(),
		Type:    typ,
		Props:   props,
		Content: marshalInline(items),
	}, nil
}

func codeBlock(lang, code string) Block {
	return Block{
		ID:      uuid.NewString(),
		Type:    blocktype.CodeBlock,
		Props:   map[string]any{"language": lang},
		Content: marshalInline([]Inline{{Type: "text", Text: code, Styles: map[string]any{}}}),
	}
}

// dividerBlock builds a BlockNote divider block. It carries no props and no
// content ("content: none" in BlockNote's default schema) and renders as an
// <hr> in the editor.
func dividerBlock() Block {
	return Block{
		ID:   uuid.NewString(),
		Type: blocktype.Divider,
	}
}

// isTableStart reports whether the line at index i begins a GFM pipe table: a
// row containing a pipe, immediately followed by a delimiter row (| --- | --- |).
func isTableStart(lines []string, i int) bool {
	if !strings.Contains(strings.TrimSpace(lines[i]), "|") {
		return false
	}
	if i+1 >= len(lines) {
		return false
	}
	return tableSepRe.MatchString(strings.TrimSpace(lines[i+1]))
}

// splitTableRow splits a GFM table row into trimmed cell texts, dropping the
// optional leading and trailing pipes.
func splitTableRow(line string) []string {
	s := strings.TrimSpace(line)
	s = strings.TrimPrefix(s, "|")
	s = strings.TrimSuffix(s, "|")
	parts := strings.Split(s, "|")
	cells := make([]string, len(parts))
	for i, p := range parts {
		cells[i] = strings.TrimSpace(p)
	}
	return cells
}

// tableBlock builds a BlockNote table block from parsed rows of cell text. The
// first row is treated as the header. Cell text is parsed for inline styles.
func tableBlock(rows [][]string) (Block, error) {
	cols := 0
	for _, r := range rows {
		if len(r) > cols {
			cols = len(r)
		}
	}
	widths := make([]any, cols)
	jsonRows := make([]map[string]any, 0, len(rows))
	for _, r := range rows {
		cells := make([]map[string]any, 0, cols)
		for c := 0; c < cols; c++ {
			text := ""
			if c < len(r) {
				text = r[c]
			}
			items, err := parseInline(text)
			if err != nil {
				return Block{}, err
			}
			cells = append(cells, map[string]any{
				"type":    "tableCell",
				"content": items,
				"props":   map[string]any{},
			})
		}
		jsonRows = append(jsonRows, map[string]any{"cells": cells})
	}
	content, err := json.Marshal(map[string]any{
		"type":         "tableContent",
		"columnWidths": widths,
		"rows":         jsonRows,
	})
	if err != nil {
		return Block{}, err
	}
	return Block{
		ID:      uuid.NewString(),
		Type:    blocktype.Table,
		Content: content,
	}, nil
}

func marshalInline(items []Inline) json.RawMessage {
	if items == nil {
		items = []Inline{}
	}
	data, err := json.Marshal(items)
	if err != nil {
		return json.RawMessage("[]")
	}
	return json.RawMessage(data)
}

// --- inline parsing (Markdown -> []Inline) ---

func parseInline(s string) ([]Inline, error) {
	out := []Inline{}
	var buf strings.Builder
	flush := func() {
		if buf.Len() > 0 {
			out = append(out, Inline{Type: "text", Text: buf.String(), Styles: map[string]any{}})
			buf.Reset()
		}
	}

	for i := 0; i < len(s); {
		switch {
		case s[i] == '`':
			if end := strings.IndexByte(s[i+1:], '`'); end >= 0 {
				flush()
				out = append(out, Inline{Type: "text", Text: s[i+1 : i+1+end], Styles: map[string]any{"code": true}})
				i += end + 2
				continue
			}
		case s[i] == '[':
			if label, href, n, ok := matchLink(s[i:]); ok {
				if err := checkHref(href); err != nil {
					return nil, err
				}
				content, err := parseInline(label)
				if err != nil {
					return nil, err
				}
				flush()
				out = append(out, Inline{Type: "link", Href: href, Content: content})
				i += n
				continue
			}
		case strings.HasPrefix(s[i:], "**"):
			if inner, n, ok := matchDelim(s[i:], "**"); ok {
				items, err := parseInline(inner)
				if err != nil {
					return nil, err
				}
				flush()
				out = append(out, applyStyle(items, "bold")...)
				i += n
				continue
			}
		case strings.HasPrefix(s[i:], "~~"):
			if inner, n, ok := matchDelim(s[i:], "~~"); ok {
				items, err := parseInline(inner)
				if err != nil {
					return nil, err
				}
				flush()
				out = append(out, applyStyle(items, "strike")...)
				i += n
				continue
			}
		case s[i] == '*' || s[i] == '_':
			if inner, n, ok := matchDelim(s[i:], string(s[i])); ok && (s[i] == '*' || !intraword(s, i, n)) {
				items, err := parseInline(inner)
				if err != nil {
					return nil, err
				}
				flush()
				out = append(out, applyStyle(items, "italic")...)
				i += n
				continue
			}
		}
		buf.WriteByte(s[i])
		i++
	}
	flush()
	return out, nil
}

// intraword reports whether the delimiter run s[i:i+n] touches a letter or
// digit on the outside, as in snake_case_names, where '_' is literal.
func intraword(s string, i, n int) bool {
	prev, _ := utf8.DecodeLastRuneInString(s[:i])
	next, _ := utf8.DecodeRuneInString(s[i+n:])
	return isWordRune(prev) || isWordRune(next)
}

func isWordRune(r rune) bool {
	return unicode.IsLetter(r) || unicode.IsDigit(r)
}

// checkHref allows only links that cannot run code or read local files when a
// surface renders them.
func checkHref(href string) error {
	u, err := url.Parse(href)
	if err != nil {
		return fmt.Errorf("invalid link URL %q: %w", href, err)
	}
	switch strings.ToLower(u.Scheme) {
	case "", "http", "https", "mailto":
		return nil
	}
	return fmt.Errorf("link URL %q uses disallowed scheme %q (allowed: http, https, mailto, or a relative path)", href, u.Scheme)
}

// matchDelim matches s[0:] against a balanced pair of delim, returning the inner
// text, the number of bytes consumed, and whether a non-empty match was found.
func matchDelim(s, delim string) (string, int, bool) {
	if !strings.HasPrefix(s, delim) {
		return "", 0, false
	}
	rest := s[len(delim):]
	idx := strings.Index(rest, delim)
	if idx <= 0 { // no close, or empty inner
		return "", 0, false
	}
	return rest[:idx], len(delim)*2 + idx, true
}

// matchLink matches a `[label](href)` link at the start of s. The href ends at
// the ')' that balances its parentheses.
func matchLink(s string) (label, href string, n int, ok bool) {
	closeB := strings.IndexByte(s, ']')
	if closeB < 1 || closeB+1 >= len(s) || s[closeB+1] != '(' {
		return "", "", 0, false
	}
	rest := s[closeB+2:]
	depth := 0
	for j := 0; j < len(rest); j++ {
		switch rest[j] {
		case '(':
			depth++
		case ')':
			if depth == 0 {
				return s[1:closeB], rest[:j], closeB + 2 + j + 1, true
			}
			depth--
		}
	}
	return "", "", 0, false
}

func applyStyle(items []Inline, style string) []Inline {
	for i := range items {
		switch items[i].Type {
		case "text":
			if items[i].Styles == nil {
				items[i].Styles = map[string]any{}
			}
			items[i].Styles[style] = true
		case "link":
			items[i].Content = applyStyle(items[i].Content, style)
		}
	}
	return items
}

// --- inline rendering ([]Inline -> Markdown) ---

func renderInline(raw json.RawMessage) string {
	items, err := decodeInline(raw)
	if err != nil {
		return ""
	}
	return inlineToMarkdown(items)
}

func inlineToMarkdown(items []Inline) string {
	var sb strings.Builder
	for _, it := range items {
		switch it.Type {
		case "text":
			sb.WriteString(styleWrap(it.Text, it.Styles))
		case "link":
			sb.WriteString("[" + inlineToMarkdown(it.Content) + "](" + it.Href + ")")
		}
	}
	return sb.String()
}

// styleWrap wraps text with Markdown markers. Order matters for round-tripping:
// code innermost, then strike, italic, and bold outermost. Italic uses '*' so it
// survives intraword, except inside bold, where '***' would misparse and the
// surrounding '**' keeps '_' from touching a word character.
func styleWrap(text string, styles map[string]any) string {
	t := text
	if boolFrom(styles, blocktype.StyleCode) {
		t = "`" + t + "`"
	}
	if boolFrom(styles, blocktype.StyleStrike) {
		t = "~~" + t + "~~"
	}
	if boolFrom(styles, blocktype.StyleItalic) {
		marker := "*"
		if boolFrom(styles, blocktype.StyleBold) {
			marker = "_"
		}
		t = marker + t + marker
	}
	if boolFrom(styles, blocktype.StyleBold) {
		t = "**" + t + "**"
	}
	return t
}

func plainText(raw json.RawMessage) string {
	items, err := decodeInline(raw)
	if err != nil {
		return ""
	}
	var sb strings.Builder
	var walk func([]Inline)
	walk = func(items []Inline) {
		for _, it := range items {
			if it.Type == "text" {
				sb.WriteString(it.Text)
			}
			if len(it.Content) > 0 {
				walk(it.Content)
			}
		}
	}
	walk(items)
	return sb.String()
}

func renderTable(b *strings.Builder, indent string, raw json.RawMessage) {
	var tc struct {
		Rows []struct {
			Cells []struct {
				Content []Inline `json:"content"`
			} `json:"cells"`
		} `json:"rows"`
	}
	if err := json.Unmarshal(raw, &tc); err != nil || len(tc.Rows) == 0 {
		return
	}
	for ri, row := range tc.Rows {
		cells := make([]string, 0, len(row.Cells))
		for _, c := range row.Cells {
			cells = append(cells, inlineToMarkdown(c.Content))
		}
		fmt.Fprintf(b, "%s| %s |\n", indent, strings.Join(cells, " | "))
		if ri == 0 {
			seps := make([]string, len(cells))
			for i := range seps {
				seps[i] = "---"
			}
			fmt.Fprintf(b, "%s| %s |\n", indent, strings.Join(seps, " | "))
		}
	}
	b.WriteString("\n")
}

// --- helpers ---

func decodeInline(raw json.RawMessage) ([]Inline, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var items []Inline
	if err := json.Unmarshal(raw, &items); err != nil {
		return nil, err
	}
	return items, nil
}

func propInt(props map[string]any, key string, def int) int {
	if props == nil {
		return def
	}
	switch v := props[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	}
	return def
}

func propString(props map[string]any, key, def string) string {
	if props == nil {
		return def
	}
	if s, ok := props[key].(string); ok {
		return s
	}
	return def
}

func propBool(props map[string]any, key string, def bool) bool {
	if props == nil {
		return def
	}
	if v, ok := props[key].(bool); ok {
		return v
	}
	return def
}

func boolFrom(styles map[string]any, key string) bool {
	if styles == nil {
		return false
	}
	v, _ := styles[key].(bool)
	return v
}
