package export

import (
	"encoding/json"
	"strings"
	"testing"
)

func decodeImported(t *testing.T, blocks json.RawMessage) []map[string]any {
	t.Helper()
	doc, err := decodeDocument(blocks)
	if err != nil {
		t.Fatalf("imported blocks are not valid JSON: %v", err)
	}
	return documentContent(doc)
}

func importedTypes(nodes []map[string]any) []string {
	types := make([]string, 0, len(nodes))
	for _, node := range nodes {
		types = append(types, nodeType(node))
	}
	return types
}

func findImported(nodes []map[string]any, kind string) map[string]any {
	for _, node := range nodes {
		if nodeType(node) == kind {
			return node
		}
		if found := findImported(childNodes(node), kind); found != nil {
			return found
		}
	}
	return nil
}

func TestConvertMarkdownTakesTitleFromFirstH1(t *testing.T) {
	source := "---\nid: 123\ntitle: Frontmatter Title\n---\n\n# Real Title\n\nBody text.\n"
	title, blocks, err := ConvertMarkdown("file.md", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	if title != "Real Title" {
		t.Fatalf("title = %q, want Real Title", title)
	}
	nodes := decodeImported(t, blocks)
	if len(nodes) != 1 || nodeType(nodes[0]) != "paragraph" {
		t.Fatalf("heading used as title must be consumed, got %v", importedTypes(nodes))
	}
	if textContent(nodes[0]) != "Body text." {
		t.Fatalf("body text = %q", textContent(nodes[0]))
	}
}

func TestConvertMarkdownFallsBackToFilename(t *testing.T) {
	title, _, err := ConvertMarkdown("My Notes.md", []byte("No heading here."))
	if err != nil {
		t.Fatal(err)
	}
	if title != "My Notes" {
		t.Fatalf("title = %q, want My Notes", title)
	}
}

func TestConvertMarkdownMapsSupportedSyntax(t *testing.T) {
	source := strings.Join([]string{
		"## Heading",
		"",
		"Paragraph with **bold**, *italic*, ~~strike~~, `code`, and [link](https://example.com).",
		"",
		"- one",
		"- two",
		"  - nested",
		"",
		"1. first",
		"2. second",
		"",
		"- [x] done",
		"- [ ] todo",
		"",
		"```go",
		"fmt.Println(\"hi\")",
		"```",
		"",
		"> quoted",
		"",
		"> [!WARNING] ⚠️",
		"> careful",
		"",
		"---",
		"",
		"| a | b |",
		"| --- | --- |",
		"| 1 | 2 |",
		"",
		"![alt](https://example.com/pic.png \"title\")",
		"",
	}, "\n")

	_, blocks, err := ConvertMarkdown("import.md", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	nodes := decodeImported(t, blocks)

	heading := findImported(nodes, "heading")
	if heading == nil || int(attrFloat(heading, "level", 0)) != 2 {
		t.Fatalf("heading missing or wrong level: %v", importedTypes(nodes))
	}

	paragraphs := 0
	var marked bool
	for _, node := range nodes {
		if nodeType(node) != "paragraph" {
			continue
		}
		paragraphs++
		for _, child := range childNodes(node) {
			if textContent(child) == "bold" && hasMark(marksOf(child), "bold") {
				marked = true
			}
		}
	}
	if paragraphs == 0 || !marked {
		t.Fatalf("paragraph marks missing: %v", nodes)
	}

	bullet := findImported(nodes, "bulletList")
	if bullet == nil || len(childNodes(bullet)) != 2 {
		t.Fatalf("bullet list missing: %v", importedTypes(nodes))
	}
	ordered := findImported(nodes, "orderedList")
	if ordered == nil || int(attrFloat(ordered, "start", 0)) != 1 {
		t.Fatalf("ordered list missing: %v", importedTypes(nodes))
	}
	tasks := findImported(nodes, "taskList")
	if tasks == nil || len(childNodes(tasks)) != 2 {
		t.Fatalf("task list missing: %v", importedTypes(nodes))
	}
	if !attrBool(childNodes(tasks)[0], "checked", false) || attrBool(childNodes(tasks)[1], "checked", true) {
		t.Fatalf("task checked states wrong: %v", childNodes(tasks))
	}

	code := findImported(nodes, "codeBlock")
	if code == nil || attrString(code, "language") != "go" || !strings.Contains(nodeText(code), "fmt.Println") {
		t.Fatalf("code block missing: %v", nodes)
	}

	quote := findImported(nodes, "blockquote")
	if quote == nil || !strings.Contains(textContent(quote), "quoted") {
		t.Fatalf("blockquote missing: %v", importedTypes(nodes))
	}

	callout := findImported(nodes, "callout")
	if callout == nil {
		t.Fatalf("callout missing: %v", importedTypes(nodes))
	}
	if attrString(callout, "color") != "amber" || attrString(callout, "icon") != "⚠️" {
		t.Fatalf("callout attrs = %v", nodeAttrs(callout))
	}
	if !strings.Contains(textContent(callout), "careful") {
		t.Fatalf("callout body missing")
	}

	if findImported(nodes, "horizontalRule") == nil {
		t.Fatalf("horizontal rule missing: %v", importedTypes(nodes))
	}

	table := findImported(nodes, "table")
	if table == nil || len(childNodes(table)) != 2 {
		t.Fatalf("table missing: %v", importedTypes(nodes))
	}
	headerCells := childNodes(childNodes(table)[0])
	if len(headerCells) != 2 || nodeType(headerCells[0]) != "tableHeader" {
		t.Fatalf("table header cells wrong: %v", childNodes(table))
	}
	bodyCells := childNodes(childNodes(table)[1])
	if len(bodyCells) != 2 || nodeType(bodyCells[0]) != "tableCell" {
		t.Fatalf("table body cells wrong: %v", childNodes(table))
	}

	image := findImported(nodes, "image")
	if image == nil || attrString(image, "src") != "https://example.com/pic.png" || attrString(image, "alt") != "alt" {
		t.Fatalf("image missing or wrong: %v", nodes)
	}
	if attrString(image, "title") != "title" {
		t.Fatalf("image title missing: %v", nodeAttrs(image))
	}
}

func TestConvertMarkdownPreservesUnknownHTMLAsText(t *testing.T) {
	source := `<custom-tag data-x="1">hello</custom-tag>`

	_, blocks, err := ConvertMarkdown("unknown.md", []byte(source))
	if err != nil {
		t.Fatal(err)
	}
	nodes := decodeImported(t, blocks)
	if len(nodes) == 0 {
		t.Fatal("unknown HTML was dropped")
	}
	text := textContent(nodes[0])
	if !strings.Contains(text, "<custom-tag") || !strings.Contains(text, "hello") {
		t.Fatalf("unknown HTML not preserved as text: %q", text)
	}
}

func TestExportImportRoundTripSupportedNodes(t *testing.T) {
	asset := strings.Repeat("34", 32) + ".png"
	blocks := docJSON(t,
		map[string]any{"type": "heading", "attrs": map[string]any{"level": 2}, "content": anySlice([]map[string]any{textNode("Section")})},
		paragraph(textNode("plain "), textNode("bold", map[string]any{"type": "bold"}), textNode(" and "), textNode("code", map[string]any{"type": "code"})),
		map[string]any{"type": "bulletList", "content": anySlice([]map[string]any{
			{"type": "listItem", "content": anySlice([]map[string]any{paragraph(textNode("item"))})},
		})},
		map[string]any{"type": "codeBlock", "attrs": map[string]any{"language": "js"}, "content": anySlice([]map[string]any{textNode("const x = 1;\n")})},
		map[string]any{"type": "blockquote", "content": anySlice([]map[string]any{paragraph(textNode("quote"))})},
		map[string]any{"type": "callout", "attrs": map[string]any{"icon": "💡", "color": "blue"}, "content": anySlice([]map[string]any{paragraph(textNode("callout body"))})},
		map[string]any{"type": "horizontalRule"},
		map[string]any{"type": "image", "attrs": map[string]any{"src": "http://127.0.0.1:1/assets/" + asset, "alt": "pic"}},
		map[string]any{
			"type": "table",
			"content": anySlice([]map[string]any{
				{"type": "tableRow", "content": anySlice([]map[string]any{
					{"type": "tableHeader", "content": anySlice([]map[string]any{paragraph(textNode("H1"))})},
					{"type": "tableHeader", "content": anySlice([]map[string]any{paragraph(textNode("H2"))})},
				})},
				{"type": "tableRow", "content": anySlice([]map[string]any{
					{"type": "tableCell", "content": anySlice([]map[string]any{paragraph(textNode("C1"))})},
					{"type": "tableCell", "content": anySlice([]map[string]any{paragraph(textNode("C2"))})},
				})},
			}),
		},
	)

	markdown, err := RenderMarkdown(blocks, MarkdownOptions{
		AssetLink: func(name string) (string, bool) { return "./assets/" + name, true },
	})
	if err != nil {
		t.Fatal(err)
	}

	title, importedBlocks, err := ConvertMarkdown("roundtrip.md", []byte(markdown))
	if err != nil {
		t.Fatal(err)
	}
	if title != "roundtrip" {
		t.Fatalf("title = %q, want roundtrip", title)
	}
	nodes := decodeImported(t, importedBlocks)
	for _, needle := range []string{"Section", "plain", "bold", "item", "const x = 1;", "quote", "callout body", "H1", "C1"} {
		if !strings.Contains(textContent(map[string]any{"content": anySlice(nodes)}), needle) {
			t.Fatalf("round-tripped content lost %q from:\n%s", needle, markdown)
		}
	}
	for _, kind := range []string{"heading", "paragraph", "bulletList", "codeBlock", "blockquote", "callout", "horizontalRule", "image", "table"} {
		if findImported(nodes, kind) == nil {
			t.Fatalf("round trip lost node type %s: %v", kind, importedTypes(nodes))
		}
	}
	callout := findImported(nodes, "callout")
	if attrString(callout, "color") != "blue" || attrString(callout, "icon") != "💡" {
		t.Fatalf("callout round-trip attrs = %v", nodeAttrs(callout))
	}
}
