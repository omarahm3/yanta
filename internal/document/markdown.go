package document

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"

	"yanta/internal/blocktype"
)

type MarkdownConverter struct{}

func NewMarkdownConverter() *MarkdownConverter {
	return &MarkdownConverter{}
}

func (m *MarkdownConverter) ToMarkdown(doc *DocumentFile) (string, error) {
	var lines []string

	// Add YAML frontmatter
	frontmatter := m.generateFrontmatter(&doc.Meta)
	lines = append(lines, frontmatter)

	// Canvas docs have no blocks — a plain block loop would emit a frontmatter-
	// only file and silently drop the whole drawing. Export the text elements so
	// the markdown at least carries the canvas's readable content plus a note.
	if doc.Kind == DocumentKindCanvas {
		lines = append(lines, "", "> Canvas document — visual content is only viewable in the app; its text is exported below.")
		for _, text := range extractCanvasText(doc.Scene) {
			lines = append(lines, "", text)
		}
		return strings.Join(lines, "\n"), nil
	}

	for _, block := range doc.Blocks {
		m.convertBlock(block, &lines, 0)
	}

	return strings.Join(lines, "\n"), nil
}

func (m *MarkdownConverter) generateFrontmatter(meta *DocumentMeta) string {
	var lines []string

	lines = append(lines, "---")
	lines = append(lines, "title: "+strconv.Quote(meta.Title))
	lines = append(lines, "project: "+strconv.Quote(meta.Project))

	if len(meta.Tags) > 0 {
		lines = append(lines, "tags:")
		for _, tag := range meta.Tags {
			lines = append(lines, "  - "+strconv.Quote(tag))
		}
	}

	if len(meta.Aliases) > 0 {
		lines = append(lines, "aliases:")
		for _, alias := range meta.Aliases {
			lines = append(lines, "  - "+strconv.Quote(alias))
		}
	}

	lines = append(lines, fmt.Sprintf("created: %s", meta.Created.Format("2006-01-02T15:04:05Z07:00")))
	lines = append(lines, fmt.Sprintf("updated: %s", meta.Updated.Format("2006-01-02T15:04:05Z07:00")))
	lines = append(lines, "---")

	return strings.Join(lines, "\n")
}

func (m *MarkdownConverter) convertBlock(block BlockNoteBlock, lines *[]string, depth int) {
	switch block.Type {
	case blocktype.Heading:
		m.convertHeading(block, lines)
	case blocktype.Paragraph:
		m.convertParagraph(block, lines)
	case blocktype.CodeBlock:
		m.convertCodeBlock(block, lines)
	case blocktype.BulletListItem:
		m.convertBulletListItem(block, lines, depth)
	case blocktype.NumberedListItem:
		m.convertNumberedListItem(block, lines, depth)
	case blocktype.CheckListItem:
		m.convertCheckListItem(block, lines, depth)
	case blocktype.Image:
		m.convertImage(block, lines)
	case blocktype.File:
		m.convertFile(block, lines)
	case blocktype.Quote:
		m.convertQuote(block, lines)
	case blocktype.Table:
		m.convertTable(block, lines)
	case blocktype.Divider:
		*lines = append(*lines, "", "---")
	default:
		text := m.extractFormattedText(block.Content)
		if text != "" {
			*lines = append(*lines, text)
		}
	}

	for _, child := range block.Children {
		m.convertBlock(child, lines, depth+1)
	}
}

func (m *MarkdownConverter) extractFormattedText(rawContent json.RawMessage) string {
	if len(rawContent) == 0 {
		return ""
	}

	var inlineContent []BlockNoteContent
	if err := json.Unmarshal(rawContent, &inlineContent); err != nil {
		return ""
	}

	return m.formatInlineContent(inlineContent)
}

func (m *MarkdownConverter) formatInlineContent(inlineContent []BlockNoteContent) string {
	var parts []string
	for _, item := range inlineContent {
		switch item.Type {
		case blocktype.InlineText:
			if item.Text != "" {
				parts = append(parts, m.formatTextWithStyles(item.Text, item.Styles))
			}
		case blocktype.InlineLink:
			if len(item.Content) > 0 {
				linkText := m.formatInlineContent(item.Content)
				if linkText != "" {
					parts = append(parts, fmt.Sprintf("[%s](%s)", linkText, item.Href))
				}
			}
		}
	}
	return strings.Join(parts, "")
}

func (m *MarkdownConverter) formatTextWithStyles(text string, styles map[string]any) string {
	if styles == nil {
		return text
	}

	result := text

	if bold, ok := styles[blocktype.StyleBold].(bool); ok && bold {
		result = "**" + result + "**"
	}

	if italic, ok := styles[blocktype.StyleItalic].(bool); ok && italic {
		result = "*" + result + "*"
	}

	if code, ok := styles[blocktype.StyleCode].(bool); ok && code {
		result = "`" + result + "`"
	}

	if strike, ok := styles[blocktype.StyleStrike].(bool); ok && strike {
		result = "~~" + result + "~~"
	}

	return result
}

func (m *MarkdownConverter) convertHeading(block BlockNoteBlock, lines *[]string) {
	text := m.extractFormattedText(block.Content)
	if text == "" {
		return
	}

	level := PropInt(block.Props, "level", 1)

	prefix := strings.Repeat("#", level)
	*lines = append(*lines, "", fmt.Sprintf("%s %s", prefix, text))
}

func (m *MarkdownConverter) convertParagraph(block BlockNoteBlock, lines *[]string) {
	text := m.extractFormattedText(block.Content)
	if text == "" {
		return
	}

	*lines = append(*lines, "", text)
}

func (m *MarkdownConverter) convertCodeBlock(block BlockNoteBlock, lines *[]string) {
	text := m.extractFormattedText(block.Content)
	if text == "" {
		return
	}

	language := ""
	if block.Props != nil {
		if lang, ok := block.Props["language"].(string); ok {
			language = lang
		}
	}

	*lines = append(*lines, "", fmt.Sprintf("```%s", language))
	*lines = append(*lines, text)
	*lines = append(*lines, "```")
}

func (m *MarkdownConverter) convertBulletListItem(block BlockNoteBlock, lines *[]string, depth int) {
	text := m.extractFormattedText(block.Content)
	if text == "" {
		return
	}

	indent := strings.Repeat("  ", depth)
	*lines = append(*lines, fmt.Sprintf("%s- %s", indent, text))
}

func (m *MarkdownConverter) convertNumberedListItem(block BlockNoteBlock, lines *[]string, depth int) {
	text := m.extractFormattedText(block.Content)
	if text == "" {
		return
	}

	indent := strings.Repeat("  ", depth)
	*lines = append(*lines, fmt.Sprintf("%s1. %s", indent, text))
}

func (m *MarkdownConverter) convertCheckListItem(block BlockNoteBlock, lines *[]string, depth int) {
	text := m.extractFormattedText(block.Content)
	if text == "" {
		return
	}

	checked := false
	if block.Props != nil {
		if chk, ok := block.Props["checked"].(bool); ok {
			checked = chk
		}
	}

	checkbox := "[ ]"
	if checked {
		checkbox = "[x]"
	}

	indent := strings.Repeat("  ", depth)
	*lines = append(*lines, fmt.Sprintf("%s- %s %s", indent, checkbox, text))
}

func (m *MarkdownConverter) convertImage(block BlockNoteBlock, lines *[]string) {
	props := block.Props
	if props == nil {
		return
	}

	url, ok := props["url"].(string)
	if !ok || url == "" {
		return
	}

	caption := ""
	if cap, ok := props["caption"].(string); ok {
		caption = cap
	}

	*lines = append(*lines, "", fmt.Sprintf("![%s](%s)", caption, url))
}

func (m *MarkdownConverter) convertFile(block BlockNoteBlock, lines *[]string) {
	props := block.Props
	if props == nil {
		return
	}

	url, ok := props["url"].(string)
	if !ok || url == "" {
		return
	}

	name := "file"
	if n, ok := props["name"].(string); ok && n != "" {
		name = n
	}

	*lines = append(*lines, "", fmt.Sprintf("[%s](%s)", name, url))
}

func (m *MarkdownConverter) convertQuote(block BlockNoteBlock, lines *[]string) {
	text := m.extractFormattedText(block.Content)
	if text == "" {
		return
	}

	*lines = append(*lines, "", fmt.Sprintf("> %s", text))
}

func (m *MarkdownConverter) convertTable(block BlockNoteBlock, lines *[]string) {
	if len(block.Content) == 0 {
		return
	}

	var table TableContent
	if err := json.Unmarshal(block.Content, &table); err != nil {
		return
	}

	if len(table.Rows) == 0 {
		return
	}

	*lines = append(*lines, "")

	for i, row := range table.Rows {
		var cells []string
		for _, cell := range row.Cells {
			text := m.formatInlineContent(cell.Content)
			cells = append(cells, text)
		}
		*lines = append(*lines, "| "+strings.Join(cells, " | ")+" |")

		if i == 0 {
			separator := make([]string, len(cells))
			for j := range separator {
				separator[j] = "---"
			}
			*lines = append(*lines, "| "+strings.Join(separator, " | ")+" |")
		}
	}
}
