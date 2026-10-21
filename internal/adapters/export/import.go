package export

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode"

	"github.com/yuin/goldmark"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	extast "github.com/yuin/goldmark/extension/ast"
	"github.com/yuin/goldmark/text"
)

// calloutMarkerPattern matches the GitHub-style alert marker exported for
// callouts, with an optional icon after it.
var calloutMarkerPattern = regexp.MustCompile(`^\[!(NOTE|TIP|IMPORTANT|WARNING|CAUTION)\][ \t]*(.*)$`)

type calloutStyle struct {
	icon  string
	color string
}

var calloutStyles = map[string]calloutStyle{
	"NOTE":      {icon: "💡", color: "blue"},
	"TIP":       {icon: "✨", color: "green"},
	"IMPORTANT": {icon: "❗", color: "blue"},
	"WARNING":   {icon: "⚠️", color: "amber"},
	"CAUTION":   {icon: "🚨", color: "red"},
}

// ConvertMarkdown parses Markdown into TipTap JSON blocks. The page title is
// the first level-1 heading, which is consumed from the body, or the file name.
// Unsupported syntax is preserved as text or a fenced code block: importing
// never loses content.
func ConvertMarkdown(name string, data []byte) (string, json.RawMessage, error) {
	source := bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	body, meta := stripFrontmatter(source)

	md := goldmark.New(goldmark.WithExtensions(extension.GFM))
	document := md.Parser().Parse(text.NewReader(body))
	blocks := convertBlocks(document, body)

	title, blocks := takeTitle(blocks, name, meta)
	payload := map[string]any{
		"type":    "doc",
		"content": anySlice(blocks),
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", nil, fmt.Errorf("failed to encode imported blocks: %w", err)
	}
	return title, encoded, nil
}

// stripFrontmatter removes a leading YAML block. The renderer writes one on
// export, so an exported page re-imports without its metadata turning into
// document text. Only simple scalar keys are understood.
func stripFrontmatter(data []byte) ([]byte, map[string]string) {
	lines := splitLines(data)
	if len(lines) < 2 || strings.TrimSpace(strings.TrimSuffix(string(lines[0]), "\r")) != "---" {
		return data, nil
	}
	end := -1
	for i := 1; i < len(lines); i++ {
		line := strings.TrimSpace(strings.TrimSuffix(string(lines[i]), "\r"))
		if line == "---" || line == "..." {
			end = i
			break
		}
	}
	if end == -1 {
		return data, nil
	}

	meta := make(map[string]string)
	for _, line := range lines[1:end] {
		key, value, ok := strings.Cut(strings.TrimSuffix(string(line), "\r"), ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		if unquoted, err := strconv.Unquote(value); err == nil {
			value = unquoted
		}
		if key != "" {
			meta[key] = value
		}
	}

	var body bytes.Buffer
	for _, line := range lines[end+1:] {
		body.Write(line)
	}
	return body.Bytes(), meta
}

func splitLines(data []byte) [][]byte {
	if len(data) == 0 {
		return nil
	}
	lines := bytes.SplitAfter(data, []byte("\n"))
	if len(lines) > 0 && len(lines[len(lines)-1]) == 0 {
		lines = lines[:len(lines)-1]
	}
	return lines
}

func takeTitle(blocks []map[string]any, name string, meta map[string]string) (string, []map[string]any) {
	for index, block := range blocks {
		if nodeType(block) != "heading" || int(attrFloat(block, "level", 1)) != 1 {
			continue
		}
		title := strings.TrimSpace(textContent(block))
		if title == "" {
			continue
		}
		return title, append(blocks[:index:index], blocks[index+1:]...)
	}

	if title := filenameTitle(name); title != "" {
		return title, blocks
	}
	if title := strings.TrimSpace(meta["title"]); title != "" {
		return title, blocks
	}
	return "Untitled", blocks
}

func filenameTitle(name string) string {
	if name == "" {
		return ""
	}
	base := filepath.Base(name)
	return strings.TrimSpace(strings.TrimSuffix(base, filepath.Ext(base)))
}

func convertBlocks(parent ast.Node, source []byte) []map[string]any {
	blocks := make([]map[string]any, 0, parent.ChildCount())
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		blocks = append(blocks, convertBlock(child, source)...)
	}
	return blocks
}

func convertBlock(node ast.Node, source []byte) []map[string]any {
	switch typed := node.(type) {
	case *ast.Heading:
		return []map[string]any{headingNode(typed.Level, inlineNodes(typed, source))}
	case *ast.Paragraph:
		return []map[string]any{paragraphNode(inlineNodes(typed, source))}
	case *ast.TextBlock:
		return []map[string]any{paragraphNode(inlineNodes(typed, source))}
	case *ast.Blockquote:
		children := convertBlocks(typed, source)
		if callout, ok := makeCallout(children); ok {
			return []map[string]any{callout}
		}
		if len(children) == 0 {
			return nil
		}
		return []map[string]any{{"type": "blockquote", "content": anySlice(children)}}
	case *ast.List:
		return []map[string]any{convertList(typed, source)}
	case *ast.FencedCodeBlock:
		language := string(typed.Language(source))
		return []map[string]any{codeBlockNode(language, codeBlockText(typed, source))}
	case *ast.CodeBlock:
		return []map[string]any{codeBlockNode("", codeBlockText(typed, source))}
	case *ast.ThematicBreak:
		return []map[string]any{{"type": "horizontalRule"}}
	case *ast.HTMLBlock:
		text := htmlBlockText(typed, source)
		if strings.TrimSpace(text) == "" {
			return nil
		}
		return []map[string]any{paragraphNode([]map[string]any{{"type": "text", "text": text}})}
	case *extast.Table:
		return []map[string]any{convertTable(typed, source)}
	default:
		if node.FirstChild() != nil {
			return convertBlocks(node, source)
		}
		text := strings.TrimSpace(string(node.Text(source)))
		if text == "" {
			return nil
		}
		return []map[string]any{paragraphNode([]map[string]any{{"type": "text", "text": text}})}
	}
}

func headingNode(level int, content []map[string]any) map[string]any {
	return map[string]any{
		"type":    "heading",
		"attrs":   map[string]any{"level": level},
		"content": anySlice(content),
	}
}

func paragraphNode(content []map[string]any) map[string]any {
	if content == nil {
		content = []map[string]any{}
	}
	return map[string]any{"type": "paragraph", "content": anySlice(content)}
}

func codeBlockNode(language, code string) map[string]any {
	node := map[string]any{"type": "codeBlock", "attrs": map[string]any{"language": language}}
	if code != "" {
		node["content"] = []any{map[string]any{"type": "text", "text": code}}
	}
	return node
}

func convertList(list *ast.List, source []byte) map[string]any {
	taskList := isTaskList(list)
	kind := "bulletList"
	attrs := map[string]any{}
	if list.IsOrdered() {
		kind = "orderedList"
		attrs["start"] = list.Start
	}
	if taskList {
		kind = "taskList"
		attrs = map[string]any{}
	}

	items := make([]any, 0, list.ChildCount())
	for child := list.FirstChild(); child != nil; child = child.NextSibling() {
		item, ok := child.(*ast.ListItem)
		if !ok {
			continue
		}
		content := convertBlocks(item, source)
		if len(content) == 0 {
			content = []map[string]any{paragraphNode(nil)}
		}
		if taskList {
			checked, _ := taskState(item)
			items = append(items, map[string]any{
				"type":    "taskItem",
				"attrs":   map[string]any{"checked": checked},
				"content": anySlice(content),
			})
			continue
		}
		items = append(items, map[string]any{
			"type":    "listItem",
			"content": anySlice(content),
		})
	}

	return map[string]any{"type": kind, "attrs": attrs, "content": items}
}

func isTaskList(list *ast.List) bool {
	first := list.FirstChild()
	if first == nil {
		return false
	}
	_, ok := taskState(first)
	return ok
}

func taskState(item ast.Node) (bool, bool) {
	block := item.FirstChild()
	if block == nil {
		return false, false
	}
	for child := block.FirstChild(); child != nil; child = child.NextSibling() {
		if box, ok := child.(*extast.TaskCheckBox); ok {
			return box.IsChecked, true
		}
	}
	return false, false
}

func codeBlockText(node ast.Node, source []byte) string {
	var b strings.Builder
	lines := node.Lines()
	for i := range lines.Len() {
		segment := lines.At(i)
		b.Write(segment.Value(source))
	}
	return b.String()
}

func htmlBlockText(node *ast.HTMLBlock, source []byte) string {
	var b strings.Builder
	lines := node.Lines()
	for i := range lines.Len() {
		segment := lines.At(i)
		b.Write(segment.Value(source))
	}
	if node.HasClosure() {
		b.Write(node.ClosureLine.Value(source))
	}
	return b.String()
}

func convertTable(table *extast.Table, source []byte) map[string]any {
	rows := make([]any, 0, table.ChildCount())
	for child := table.FirstChild(); child != nil; child = child.NextSibling() {
		switch row := child.(type) {
		case *extast.TableHeader:
			rows = append(rows, map[string]any{"type": "tableRow", "content": convertTableCells(row, source, true)})
		case *extast.TableRow:
			rows = append(rows, map[string]any{"type": "tableRow", "content": convertTableCells(row, source, false)})
		}
	}
	return map[string]any{"type": "table", "content": rows}
}

func convertTableCells(row ast.Node, source []byte, header bool) []any {
	cells := make([]any, 0, row.ChildCount())
	for cellNode := row.FirstChild(); cellNode != nil; cellNode = cellNode.NextSibling() {
		cellType := "tableCell"
		if header {
			cellType = "tableHeader"
		}
		content := convertBlocks(cellNode, source)
		if len(content) == 0 {
			content = []map[string]any{paragraphNode(nil)}
		}
		cells = append(cells, map[string]any{
			"type":    cellType,
			"attrs":   map[string]any{"colspan": 1, "rowspan": 1},
			"content": anySlice(content),
		})
	}
	return cells
}
func makeCallout(children []map[string]any) (map[string]any, bool) {
	if len(children) == 0 || nodeType(children[0]) != "paragraph" {
		return nil, false
	}
	paragraph := children[0]
	content := childNodes(paragraph)
	markerIndex := -1
	var markerParts []string
	for index, child := range content {
		if nodeType(child) != "text" {
			continue
		}
		text, _ := child["text"].(string)
		if text == "" {
			continue
		}
		markerIndex = index
		markerParts = append(markerParts, text)
		break
	}
	if markerIndex == -1 {
		return nil, false
	}

	markerText := markerParts[0]
	match := calloutMarkerPattern.FindStringSubmatch(markerText)
	if match == nil {
		return nil, false
	}
	style, known := calloutStyles[match[1]]
	if !known {
		return nil, false
	}

	rest := match[2]
	if rest != "" && isIconToken(rest) {
		style.icon = strings.TrimSpace(rest)
		rest = ""
	}
	if rest == "" {
		content = append(content[:markerIndex:markerIndex], content[markerIndex+1:]...)
	} else {
		content[markerIndex]["text"] = rest
	}

	remaining := children[1:]
	if len(content) > 0 {
		paragraph["content"] = anySlice(content)
		remaining = append([]map[string]any{paragraph}, remaining...)
	}
	if len(remaining) == 0 {
		remaining = []map[string]any{paragraphNode(nil)}
	}

	return map[string]any{
		"type":    "callout",
		"attrs":   map[string]any{"icon": style.icon, "color": style.color},
		"content": anySlice(remaining),
	}, true
}

func isIconToken(text string) bool {
	text = strings.TrimSpace(text)
	if text == "" {
		return false
	}
	count := 0
	for _, r := range text {
		if unicode.IsSpace(r) || r == 0xfe0f || r == 0x200d {
			continue
		}
		if r < 0x2000 || unicode.IsLetter(r) || unicode.IsDigit(r) {
			return false
		}
		count++
		if count > 4 {
			return false
		}
	}
	return count > 0
}

func inlineNodes(parent ast.Node, source []byte) []map[string]any {
	nodes := make([]map[string]any, 0, parent.ChildCount())
	for child := parent.FirstChild(); child != nil; child = child.NextSibling() {
		nodes = append(nodes, inlineNode(child, source)...)
	}
	return mergeInline(nodes)
}

func inlineNode(node ast.Node, source []byte) []map[string]any {
	switch typed := node.(type) {
	case *ast.Text:
		var nodes []map[string]any
		if text := string(typed.Text(source)); text != "" {
			nodes = append(nodes, map[string]any{"type": "text", "text": text})
		}
		if typed.HardLineBreak() {
			nodes = append(nodes, map[string]any{"type": "hardBreak"})
		} else if typed.SoftLineBreak() {
			nodes = append(nodes, map[string]any{"type": "text", "text": " "})
		}
		return nodes
	case *ast.String:
		if text := string(typed.Text(source)); text != "" {
			return []map[string]any{{"type": "text", "text": text}}
		}
		return nil
	case *ast.CodeSpan:
		return []map[string]any{withMark(
			map[string]any{"type": "text", "text": rawInlineText(typed, source)},
			map[string]any{"type": "code"},
		)}
	case *ast.Emphasis:
		children := inlineNodes(typed, source)
		if typed.Level >= 2 {
			return applyMark(children, map[string]any{"type": "bold"})
		}
		return applyMark(children, map[string]any{"type": "italic"})
	case *ast.Link:
		children := inlineNodes(typed, source)
		if len(children) == 0 {
			children = []map[string]any{{"type": "text", "text": string(typed.Destination)}}
		}
		return applyMark(children, map[string]any{
			"type":  "link",
			"attrs": map[string]any{"href": string(typed.Destination)},
		})
	case *ast.AutoLink:
		label := string(typed.Label(source))
		if label == "" {
			label = string(typed.URL(source))
		}
		return []map[string]any{withMark(
			map[string]any{"type": "text", "text": label},
			map[string]any{"type": "link", "attrs": map[string]any{"href": string(typed.URL(source))}},
		)}
	case *ast.Image:
		image := map[string]any{
			"type": "image",
			"attrs": map[string]any{
				"src": string(typed.Destination),
				"alt": rawInlineText(typed, source),
			},
		}
		if title := string(typed.Title); title != "" {
			image["attrs"].(map[string]any)["title"] = title
		}
		return []map[string]any{image}
	case *ast.RawHTML:
		var b strings.Builder
		for i := range typed.Segments.Len() {
			segment := typed.Segments.At(i)
			b.Write(segment.Value(source))
		}
		if b.Len() > 0 {
			return []map[string]any{{"type": "text", "text": b.String()}}
		}
		return nil
	case *extast.Strikethrough:
		return applyMark(inlineNodes(typed, source), map[string]any{"type": "strike"})
	case *extast.TaskCheckBox:
		return nil
	default:
		if node.FirstChild() != nil {
			return inlineNodes(node, source)
		}
		if text := strings.TrimSpace(string(node.Text(source))); text != "" {
			return []map[string]any{{"type": "text", "text": text}}
		}
		return nil
	}
}

func rawInlineText(node ast.Node, source []byte) string {
	var b strings.Builder
	var walk func(ast.Node)
	walk = func(current ast.Node) {
		for child := current.FirstChild(); child != nil; child = child.NextSibling() {
			switch typed := child.(type) {
			case *ast.Text:
				b.Write(typed.Text(source))
			case *ast.String:
				b.Write(typed.Text(source))
			case *ast.RawHTML:
				for i := range typed.Segments.Len() {
					segment := typed.Segments.At(i)
					b.Write(segment.Value(source))
				}
			default:
				walk(child)
			}
		}
	}
	walk(node)
	return b.String()
}

func applyMark(nodes []map[string]any, mark map[string]any) []map[string]any {
	kind := nodeType(mark)
	for _, node := range nodes {
		if nodeType(node) != "text" || hasMark(marksOf(node), kind) {
			continue
		}
		marks, _ := node["marks"].([]any)
		node["marks"] = append(marks, mark)
	}
	return nodes
}

func withMark(node map[string]any, mark map[string]any) map[string]any {
	node["marks"] = []any{mark}
	return node
}

func mergeInline(nodes []map[string]any) []map[string]any {
	merged := make([]map[string]any, 0, len(nodes))
	for _, node := range nodes {
		if nodeType(node) == "text" && len(merged) > 0 {
			last := merged[len(merged)-1]
			if nodeType(last) == "text" && marksKey(last) == marksKey(node) {
				last["text"] = last["text"].(string) + node["text"].(string)
				continue
			}
		}
		merged = append(merged, node)
	}
	return merged
}

func marksKey(node map[string]any) string {
	marks, ok := node["marks"]
	if !ok {
		return ""
	}
	encoded, err := json.Marshal(marks)
	if err != nil {
		return fmt.Sprint(marks)
	}
	return string(encoded)
}

func anySlice(nodes []map[string]any) []any {
	values := make([]any, len(nodes))
	for i, node := range nodes {
		values[i] = node
	}
	return values
}
