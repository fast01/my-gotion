package export

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"my-gotion/internal/domain"
)

// MarkdownOptions configures Markdown rendering.
type MarkdownOptions struct {
	// AssetLink maps an asset file name (assets/<name>) to the link written in
	// the Markdown body. It returns false to keep the original source, for
	// example when the asset file is missing.
	AssetLink func(assetName string) (string, bool)
}

// Frontmatter renders the YAML block that opens an exported page.
func Frontmatter(doc domain.PageDoc) string {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("id: " + doc.ID + "\n")
	b.WriteString("title: " + strconv.Quote(doc.Title) + "\n")
	b.WriteString("created: " + formatFrontmatterTime(doc.CreatedAt) + "\n")
	b.WriteString("updated: " + formatFrontmatterTime(doc.UpdatedAt) + "\n")
	if doc.Icon != "" {
		b.WriteString("icon: " + strconv.Quote(doc.Icon) + "\n")
	}
	b.WriteString("---\n\n")
	return b.String()
}

func formatFrontmatterTime(unixMilli int64) string {
	return time.UnixMilli(unixMilli).UTC().Format(time.RFC3339)
}

// RenderPageMarkdown renders a page as GFM with YAML frontmatter.
func RenderPageMarkdown(doc domain.PageDoc, opts MarkdownOptions) (string, error) {
	body, err := RenderMarkdown(doc.Blocks, opts)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString(Frontmatter(doc))
	b.WriteString(body)
	if body != "" && !strings.HasSuffix(body, "\n") {
		b.WriteString("\n")
	}
	return b.String(), nil
}

// RenderMarkdown renders TipTap JSON blocks as GitHub Flavored Markdown.
func RenderMarkdown(blocks json.RawMessage, opts MarkdownOptions) (string, error) {
	doc, err := decodeDocument(blocks)
	if err != nil {
		return "", err
	}
	r := &markdownRenderer{opts: opts}
	return r.blocks(documentContent(doc)), nil
}

type markdownRenderer struct {
	opts MarkdownOptions
}

func (r *markdownRenderer) blocks(nodes []map[string]any) string {
	rendered := make([]string, 0, len(nodes))
	for _, node := range nodes {
		if text := r.block(node); strings.TrimSpace(text) != "" {
			rendered = append(rendered, text)
		}
	}
	return strings.Join(rendered, "\n\n")
}

func (r *markdownRenderer) block(node map[string]any) string {
	switch nodeType(node) {
	case "doc":
		return r.blocks(documentContent(node))
	case "paragraph":
		return r.inlineChildren(node)
	case "heading":
		level := int(attrFloat(node, "level", 1))
		if level < 1 {
			level = 1
		}
		if level > 6 {
			level = 6
		}
		text := r.inlineChildren(node)
		if text == "" {
			return ""
		}
		return strings.Repeat("#", level) + " " + text
	case "bulletList", "orderedList", "taskList":
		return r.list(node)
	case "listItem":
		return r.listItem(node, "- ")
	case "codeBlock":
		return r.codeBlock(attrString(node, "language"), nodeText(node))
	case "blockquote":
		body := r.blocks(childNodes(node))
		if body == "" {
			return ""
		}
		return prefixLines(body, "> ")
	case "callout":
		return r.callout(node)
	case "horizontalRule":
		return "---"
	case "image":
		return r.image(node)
	case "table":
		return r.table(node)
	case "toggle":
		return r.toggle(node)
	case "pageLink":
		title := attrString(node, "title")
		if title == "" {
			title = "Untitled"
		}
		return "[[" + title + "]]"
	case "mention":
		label := attrString(node, "label")
		if label == "" {
			label = attrString(node, "id")
		}
		return "@" + label
	case "mathBlock":
		return "$$\n" + attrString(node, "latex") + "\n$$"
	case "mathInline":
		return "$" + attrString(node, "latex") + "$"
	case "mermaid":
		return r.codeBlock("mermaid", attrString(node, "code"))
	case "columnList":
		return r.columns(node)
	case "column":
		return r.blocks(childNodes(node))
	case "embed", "bookmark", "pdf", "video", "audio":
		return mediaLink(node)
	case "toggleSummary":
		return r.inlineChildren(node)
	default:
		if children := childNodes(node); len(children) > 0 {
			return r.blocks(children)
		}
		return escapeMarkdown(textContent(node))
	}
}

func (r *markdownRenderer) inlineChildren(node map[string]any) string {
	var b strings.Builder
	for _, child := range childNodes(node) {
		b.WriteString(r.inline(child))
	}
	return b.String()
}

func (r *markdownRenderer) inline(node map[string]any) string {
	switch nodeType(node) {
	case "text":
		return r.text(node)
	case "hardBreak":
		return "  \n"
	case "image":
		return r.image(node)
	case "pageLink":
		title := attrString(node, "title")
		if title == "" {
			title = "Untitled"
		}
		return "[[" + title + "]]"
	case "mention":
		label := attrString(node, "label")
		if label == "" {
			label = attrString(node, "id")
		}
		return "@" + label
	case "mathInline":
		return "$" + attrString(node, "latex") + "$"
	default:
		if children := childNodes(node); len(children) > 0 {
			var b strings.Builder
			for _, child := range children {
				b.WriteString(r.inline(child))
			}
			return b.String()
		}
		return escapeMarkdown(textContent(node))
	}
}

func (r *markdownRenderer) text(node map[string]any) string {
	text, _ := node["text"].(string)
	if text == "" {
		return ""
	}
	marks := marksOf(node)
	if hasMark(marks, "code") {
		return codeSpan(text)
	}
	rendered := escapeMarkdown(text)
	if hasMark(marks, "bold") {
		rendered = "**" + rendered + "**"
	}
	if hasMark(marks, "italic") {
		rendered = "*" + rendered + "*"
	}
	if hasMark(marks, "strike") {
		rendered = "~~" + rendered + "~~"
	}
	if href := markAttr(marks, "link", "href"); href != "" {
		rendered = "[" + rendered + "](" + markdownLinkDestination(href) + ")"
	}
	return rendered
}

func marksOf(node map[string]any) []map[string]any {
	raw, _ := node["marks"].([]any)
	marks := make([]map[string]any, 0, len(raw))
	for _, item := range raw {
		if mark, ok := item.(map[string]any); ok {
			marks = append(marks, mark)
		}
	}
	return marks
}

func hasMark(marks []map[string]any, kind string) bool {
	for _, mark := range marks {
		if nodeType(mark) == kind {
			return true
		}
	}
	return false
}

func markAttr(marks []map[string]any, kind, key string) string {
	for _, mark := range marks {
		if nodeType(mark) == kind {
			return attrString(mark, key)
		}
	}
	return ""
}

func (r *markdownRenderer) image(node map[string]any) string {
	src := r.assetSrc(attrString(node, "src"))
	alt := attrString(node, "alt")
	if alt == "" {
		alt = textContent(node)
	}
	title := attrString(node, "title")
	alt = strings.NewReplacer(`\`, `\\`, "[", `\[`, "]", `\]`).Replace(alt)
	out := "![" + alt + "](" + markdownLinkDestination(src)
	if title != "" {
		out += ` "` + strings.ReplaceAll(title, `"`, `\"`) + `"`
	}
	return out + ")"
}

func (r *markdownRenderer) assetSrc(src string) string {
	if r.opts.AssetLink == nil {
		return src
	}
	name, ok := assetName(src)
	if !ok {
		return src
	}
	if replacement, ok := r.opts.AssetLink(name); ok {
		return replacement
	}
	return src
}

func (r *markdownRenderer) codeBlock(language, code string) string {
	fence := codeFence(code)
	if !strings.HasSuffix(code, "\n") {
		code += "\n"
	}
	if language != "" {
		return fence + language + "\n" + code + fence
	}
	return fence + "\n" + code + fence
}

func (r *markdownRenderer) callout(node map[string]any) string {
	marker := "NOTE"
	switch attrString(node, "color") {
	case "green":
		marker = "TIP"
	case "amber":
		marker = "WARNING"
	case "red":
		marker = "CAUTION"
	case "blue":
		marker = "NOTE"
	}
	header := "> [!" + marker + "]"
	if icon := attrString(node, "icon"); icon != "" {
		header += " " + icon
	}
	body := r.blocks(childNodes(node))
	if body == "" {
		return header
	}
	return header + "\n" + prefixLines(body, "> ")
}

func (r *markdownRenderer) toggle(node map[string]any) string {
	var summary string
	var body []map[string]any
	for _, child := range childNodes(node) {
		if nodeType(child) == "toggleSummary" {
			summary = textContent(child)
			continue
		}
		body = append(body, child)
	}
	var b strings.Builder
	if attrBool(node, "open", true) {
		b.WriteString("<details open>\n")
	} else {
		b.WriteString("<details>\n")
	}
	b.WriteString("<summary>" + escapeHTMLText(summary) + "</summary>\n")
	if content := r.blocks(body); content != "" {
		b.WriteString("\n" + content + "\n")
	}
	b.WriteString("</details>")
	return b.String()
}

func (r *markdownRenderer) columns(node map[string]any) string {
	parts := make([]string, 0, len(childNodes(node)))
	for _, column := range childNodes(node) {
		if text := r.block(column); strings.TrimSpace(text) != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n\n---\n\n")
}

func (r *markdownRenderer) list(node map[string]any) string {
	kind := nodeType(node)
	ordered := kind == "orderedList"
	task := kind == "taskList"
	start := int(attrFloat(node, "start", 1))
	if start < 1 {
		start = 1
	}

	lines := make([]string, 0, len(childNodes(node)))
	for index, item := range childNodes(node) {
		marker := "- "
		switch {
		case task:
			if attrBool(item, "checked", false) {
				marker = "- [x] "
			} else {
				marker = "- [ ] "
			}
		case ordered:
			marker = strconv.Itoa(start+index) + ". "
		}
		lines = append(lines, r.listItem(item, marker))
	}
	return strings.Join(lines, "\n")
}

func (r *markdownRenderer) listItem(item map[string]any, marker string) string {
	continuation := strings.Repeat(" ", len(marker))
	lines := make([]string, 0, 2+len(childNodes(item)))
	first := true

	for _, child := range childNodes(item) {
		switch nodeType(child) {
		case "paragraph":
			text := r.inlineChildren(child)
			if first {
				lines = append(lines, strings.TrimRight(marker+text, " "))
				first = false
			} else {
				lines = append(lines, strings.TrimRight(continuation+text, " "))
			}
		case "bulletList", "orderedList", "taskList":
			if first {
				lines = append(lines, strings.TrimRight(marker, " "))
				first = false
			}
			lines = append(lines, indentLines(r.list(child), len(marker)))
		default:
			rendered := r.block(child)
			if rendered == "" {
				continue
			}
			if first {
				lines = append(lines, strings.TrimRight(marker, " "))
				first = false
			}
			lines = append(lines, indentLines(rendered, len(marker)))
		}
	}
	if len(lines) == 0 {
		return strings.TrimRight(marker, " ")
	}
	return strings.Join(lines, "\n")
}

func (r *markdownRenderer) table(node map[string]any) string {
	rows := childNodes(node)
	if len(rows) == 0 {
		return ""
	}

	headers := make([][]string, 0, len(rows))
	for _, row := range rows {
		cells := make([]string, 0, len(childNodes(row)))
		headerRow := false
		for _, cell := range childNodes(row) {
			if nodeType(cell) == "tableHeader" {
				headerRow = true
			}
			cells = append(cells, r.tableCell(cell))
		}
		if headerRow {
			headers = append(headers, cells)
		}
	}

	width := 0
	for _, row := range rows {
		if n := len(childNodes(row)); n > width {
			width = n
		}
	}
	if width == 0 {
		return ""
	}

	var header []string
	bodyRows := rows
	if len(headers) > 0 {
		header = headers[0]
		bodyRows = rows[1:]
	} else {
		header = make([]string, width)
	}

	var b strings.Builder
	b.WriteString(tableLine(header, width))
	b.WriteString("\n")
	separators := make([]string, width)
	for i := range separators {
		separators[i] = "---"
	}
	b.WriteString(tableLine(separators, width))
	for _, row := range bodyRows {
		cells := make([]string, 0, len(childNodes(row)))
		for _, cell := range childNodes(row) {
			cells = append(cells, r.tableCell(cell))
		}
		b.WriteString("\n")
		b.WriteString(tableLine(cells, width))
	}
	return b.String()
}

func (r *markdownRenderer) tableCell(cell map[string]any) string {
	children := childNodes(cell)
	parts := make([]string, 0, len(children))
	for _, child := range children {
		if nodeType(child) == "paragraph" {
			parts = append(parts, r.inlineChildren(child))
			continue
		}
		parts = append(parts, r.block(child))
	}
	text := strings.Join(parts, "<br>")
	text = strings.ReplaceAll(text, "|", `\|`)
	text = strings.ReplaceAll(text, "\n", "<br>")
	return text
}

func tableLine(cells []string, width int) string {
	padded := make([]string, width)
	copy(padded, cells)
	return "| " + strings.Join(padded, " | ") + " |"
}

// mediaLink renders embed-style leaf blocks as a link line. Nothing is fetched
// and no HTML is generated: the export stays offline and deterministic.
func mediaLink(node map[string]any) string {
	src := attrString(node, "src")
	if src == "" {
		src = attrString(node, "url")
	}
	if src == "" {
		return escapeMarkdown(textContent(node))
	}
	label := attrString(node, "title")
	if label == "" {
		label = attrString(node, "name")
	}
	if label == "" {
		label = attrString(node, "caption")
	}
	if label == "" {
		label = src
	}
	line := "[" + escapeMarkdown(label) + "](" + markdownLinkDestination(src) + ")"
	if description := attrString(node, "description"); description != "" {
		line += " — " + escapeMarkdown(description)
	}
	return line
}

func codeFence(code string) string {
	longest, run := 0, 0
	for _, r := range code {
		if r == '`' {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	length := 3
	if longest >= length {
		length = longest + 1
	}
	return strings.Repeat("`", length)
}

func codeSpan(text string) string {
	longest, run := 0, 0
	for _, r := range text {
		if r == '`' {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	fence := strings.Repeat("`", longest+1)
	if strings.HasPrefix(text, "`") || strings.HasSuffix(text, "`") {
		return fence + " " + text + " " + fence
	}
	return fence + text + fence
}

func markdownLinkDestination(dest string) string {
	if dest == "" {
		return ""
	}
	if strings.ContainsAny(dest, " ()<>") {
		return "<" + strings.ReplaceAll(dest, ">", "%3E") + ">"
	}
	return dest
}

var markdownEscaper = strings.NewReplacer(
	`\`, `\\`,
	"`", "\\`",
	"*", `\*`,
	"_", `\_`,
	"[", `\[`,
	"]", `\]`,
	"~", `\~`,
	"<", `\<`,
	">", `\>`,
)

func escapeMarkdown(text string) string {
	return markdownEscaper.Replace(text)
}

func escapeHTMLText(text string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(text)
}

func prefixLines(text, prefix string) string {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line == "" {
			lines[i] = strings.TrimRight(prefix, " ")
		} else {
			lines[i] = prefix + line
		}
	}
	return strings.Join(lines, "\n")
}

func indentLines(text string, spaces int) string {
	if spaces <= 0 || text == "" {
		return text
	}
	padding := strings.Repeat(" ", spaces)
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line != "" {
			lines[i] = padding + line
		}
	}
	return strings.Join(lines, "\n")
}

// RenderDatabaseMarkdown renders a database schema and its rows as a readable
// Markdown document for the zip export.
func RenderDatabaseMarkdown(database domain.DatabaseDoc, rows []domain.PageDoc) string {
	var b strings.Builder
	b.WriteString("# " + escapeMarkdown(database.Title) + "\n\n")

	if len(database.Columns) > 0 {
		b.WriteString("| Name | Type | Options |\n| --- | --- | --- |\n")
		for _, column := range database.Columns {
			options := make([]string, 0, len(column.Options))
			for _, option := range column.Options {
				options = append(options, option.Name)
			}
			b.WriteString("| " + escapeTableCell(column.Name) + " | " + string(column.Type) + " | " + escapeTableCell(strings.Join(options, ", ")) + " |\n")
		}
		b.WriteString("\n")
	}

	if len(rows) == 0 {
		return b.String()
	}

	headers := []string{"Title"}
	for _, column := range database.Columns {
		if column.ID == "title" {
			continue
		}
		headers = append(headers, escapeTableCell(column.Name))
	}
	b.WriteString(tableHeader(headers))
	for _, row := range rows {
		cells := []string{escapeTableCell(row.Title)}
		properties := decodeProperties(row.Properties)
		for _, column := range database.Columns {
			if column.ID == "title" {
				continue
			}
			cells = append(cells, escapeTableCell(formatProperty(properties[column.ID], column)))
		}
		b.WriteString("| " + strings.Join(cells, " | ") + " |\n")
	}
	return b.String()
}

func tableHeader(headers []string) string {
	var b strings.Builder
	b.WriteString("| " + strings.Join(headers, " | ") + " |\n")
	separators := make([]string, len(headers))
	for i := range separators {
		separators[i] = "---"
	}
	b.WriteString("| " + strings.Join(separators, " | ") + " |\n")
	return b.String()
}

func escapeTableCell(text string) string {
	text = strings.ReplaceAll(text, "|", `\|`)
	return strings.ReplaceAll(text, "\n", "<br>")
}

func decodeProperties(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var properties map[string]any
	if err := json.Unmarshal(raw, &properties); err != nil {
		return nil
	}
	return properties
}

func formatProperty(value any, column domain.ColumnDef) string {
	switch typed := value.(type) {
	case nil:
		return ""
	case string:
		if column.Type == domain.ColumnTypeSelect {
			for _, option := range column.Options {
				if option.ID == typed || option.Name == typed {
					return option.Name
				}
			}
		}
		return typed
	case bool:
		if typed {
			return "true"
		}
		return "false"
	case float64:
		return strconv.FormatFloat(typed, 'f', -1, 64)
	default:
		encoded, err := json.Marshal(typed)
		if err != nil {
			return fmt.Sprint(typed)
		}
		return string(encoded)
	}
}
