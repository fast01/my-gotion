package export

import (
	"encoding/json"
	"strings"
	"testing"

	"my-gotion/internal/domain"
)

func TestRenderMarkdownCoversSupportedNodes(t *testing.T) {
	asset := strings.Repeat("ab", 32) + ".png"
	blocks := docJSON(t,
		map[string]any{
			"type":    "heading",
			"attrs":   map[string]any{"level": 2},
			"content": anySlice([]map[string]any{textNode("Intro")}),
		},
		paragraph(
			textNode("Hello "),
			textNode("bold", map[string]any{"type": "bold"}),
			textNode(" "),
			textNode("italic", map[string]any{"type": "italic"}),
			textNode(" "),
			textNode("gone", map[string]any{"type": "strike"}),
			textNode(" "),
			textNode("fmt.Println()", map[string]any{"type": "code"}),
			textNode(" "),
			textNode("link", map[string]any{"type": "link", "attrs": map[string]any{"href": "https://example.com/a b"}}),
		),
		map[string]any{
			"type": "bulletList",
			"content": anySlice([]map[string]any{
				{
					"type": "listItem",
					"content": anySlice([]map[string]any{
						paragraph(textNode("one")),
						{
							"type": "bulletList",
							"content": anySlice([]map[string]any{
								{"type": "listItem", "content": anySlice([]map[string]any{paragraph(textNode("sub"))})},
							}),
						},
					}),
				},
			}),
		},
		map[string]any{
			"type": "taskList",
			"content": anySlice([]map[string]any{
				{"type": "taskItem", "attrs": map[string]any{"checked": true}, "content": anySlice([]map[string]any{paragraph(textNode("done"))})},
				{"type": "taskItem", "attrs": map[string]any{"checked": false}, "content": anySlice([]map[string]any{paragraph(textNode("todo"))})},
			}),
		},
		map[string]any{
			"type":    "codeBlock",
			"attrs":   map[string]any{"language": "go"},
			"content": anySlice([]map[string]any{textNode("code := \"```\"\nreturn code")}),
		},
		map[string]any{"type": "blockquote", "content": anySlice([]map[string]any{paragraph(textNode("quoted"))})},
		map[string]any{
			"type":    "callout",
			"attrs":   map[string]any{"icon": "⚠️", "color": "amber"},
			"content": anySlice([]map[string]any{paragraph(textNode("careful"))}),
		},
		map[string]any{"type": "horizontalRule"},
		map[string]any{
			"type":  "image",
			"attrs": map[string]any{"src": "http://127.0.0.1:4321/assets/" + asset, "alt": "pic", "title": "A picture"},
		},
		paragraph(map[string]any{"type": "pageLink", "attrs": map[string]any{"id": "00000000-0000-4000-8000-000000000001", "title": "Other Page"}}),
		paragraph(map[string]any{"type": "mention", "attrs": map[string]any{"id": "x", "label": "Alice", "type": "user"}}),
		map[string]any{"type": "mathBlock", "attrs": map[string]any{"latex": "a^2 + b^2"}},
		paragraph(map[string]any{"type": "mathInline", "attrs": map[string]any{"latex": "x=1"}}),
		map[string]any{"type": "mermaid", "attrs": map[string]any{"code": "graph TD\nA-->B"}},
		map[string]any{
			"type": "columnList",
			"content": anySlice([]map[string]any{
				{"type": "column", "content": anySlice([]map[string]any{paragraph(textNode("left"))})},
				{"type": "column", "content": anySlice([]map[string]any{paragraph(textNode("right"))})},
			}),
		},
		map[string]any{"type": "bookmark", "attrs": map[string]any{"url": "https://example.com", "title": "Example", "description": "A site"}},
		map[string]any{"type": "embed", "attrs": map[string]any{"src": "https://youtu.be/x", "caption": "A video"}},
		map[string]any{
			"type": "table",
			"content": anySlice([]map[string]any{
				{
					"type": "tableRow",
					"content": anySlice([]map[string]any{
						{"type": "tableHeader", "content": anySlice([]map[string]any{paragraph(textNode("a|b"))})},
						{"type": "tableHeader", "content": anySlice([]map[string]any{paragraph(textNode("c"))})},
					}),
				},
				{
					"type": "tableRow",
					"content": anySlice([]map[string]any{
						{"type": "tableCell", "content": anySlice([]map[string]any{paragraph(textNode("1"))})},
						{"type": "tableCell", "content": anySlice([]map[string]any{paragraph(textNode("two\nlines"))})},
					}),
				},
			}),
		},
		map[string]any{
			"type":  "toggle",
			"attrs": map[string]any{"open": true},
			"content": anySlice([]map[string]any{
				{"type": "toggleSummary", "content": anySlice([]map[string]any{textNode("More")})},
				{"type": "toggleContent", "content": anySlice([]map[string]any{paragraph(textNode("Hidden"))})},
			}),
		},
	)

	markdown := mustRenderMarkdown(t, blocks)

	mustContain(t, markdown, "## Intro")
	mustContain(t, markdown, "Hello **bold** *italic* ~~gone~~ `fmt.Println()` [link](<https://example.com/a b>)")
	mustContain(t, markdown, "- one")
	mustContain(t, markdown, "  - sub")
	mustContain(t, markdown, "- [x] done")
	mustContain(t, markdown, "- [ ] todo")
	mustContain(t, markdown, "````go")
	mustContain(t, markdown, "> quoted")
	mustContain(t, markdown, "> [!WARNING] ⚠️")
	mustContain(t, markdown, "> careful")
	mustContain(t, markdown, "\n---\n")
	mustContain(t, markdown, "![pic](http://127.0.0.1:4321/assets/"+asset+" \"A picture\")")
	mustContain(t, markdown, "[[Other Page]]")
	mustContain(t, markdown, "@Alice")
	mustContain(t, markdown, "$$\na^2 + b^2\n$$")
	mustContain(t, markdown, "$x=1$")
	mustContain(t, markdown, "```mermaid\ngraph TD\nA-->B\n```")
	mustContain(t, markdown, "left")
	mustContain(t, markdown, "---")
	mustContain(t, markdown, "right")
	mustContain(t, markdown, "[Example](https://example.com) — A site")
	mustContain(t, markdown, "[A video](https://youtu.be/x)")
	mustContain(t, markdown, "| a\\|b | c |")
	mustContain(t, markdown, "| 1 | two<br>lines |")
	mustContain(t, markdown, "<details open>")
	mustContain(t, markdown, "<summary>More</summary>")
	mustContain(t, markdown, "Hidden")
	mustContain(t, markdown, "</details>")
}

func TestRenderMarkdownRewritesAssetLinks(t *testing.T) {
	asset := strings.Repeat("cd", 32) + ".webp"
	blocks := docJSON(t,
		map[string]any{"type": "image", "attrs": map[string]any{"src": "http://127.0.0.1:9999/assets/" + asset, "alt": "x"}},
		map[string]any{"type": "image", "attrs": map[string]any{"src": "https://remote.example/image.png", "alt": "remote"}},
	)
	markdown, err := RenderMarkdown(blocks, MarkdownOptions{
		AssetLink: func(name string) (string, bool) {
			if name == asset {
				return "./assets/" + name, true
			}
			return "", false
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, markdown, "![x](./assets/"+asset+")")
	mustContain(t, markdown, "![remote](https://remote.example/image.png)")
}

func TestRenderPageMarkdownFrontmatter(t *testing.T) {
	doc := domain.PageDoc{
		ID:        "11111111-1111-4111-8111-111111111111",
		Title:     `He said "hi"`,
		Icon:      "📘",
		CreatedAt: 1700000000000,
		UpdatedAt: 1700003600000,
		Blocks:    docJSON(t, paragraph(textNode("Body"))),
	}
	markdown, err := RenderPageMarkdown(doc, MarkdownOptions{})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, markdown, "---\nid: 11111111-1111-4111-8111-111111111111\n")
	mustContain(t, markdown, `title: "He said \"hi\""`)
	mustContain(t, markdown, "created: 2023-11-14T22:13:20Z")
	mustContain(t, markdown, "updated: 2023-11-14T23:13:20Z")
	mustContain(t, markdown, `icon: "📘"`)
	mustContain(t, markdown, "Body")
}

func TestRenderMarkdownUnknownNodeKeepsText(t *testing.T) {
	blocks := docJSON(t,
		map[string]any{"type": "futureBlock", "content": anySlice([]map[string]any{paragraph(textNode("kept"))})},
		map[string]any{"type": "futureLeaf", "text": "leaf text"},
	)
	markdown := mustRenderMarkdown(t, blocks)
	mustContain(t, markdown, "kept")
	mustContain(t, markdown, "leaf text")
}

func TestRenderDatabaseMarkdown(t *testing.T) {
	database := domain.DatabaseDoc{
		Title: "Tasks",
		Columns: []domain.ColumnDef{
			{ID: "title", Name: "Name", Type: domain.ColumnTypeText},
			{ID: "status", Name: "Status", Type: domain.ColumnTypeSelect, Options: []domain.SelectOption{{ID: "s1", Name: "Done", Color: "green"}}},
			{ID: "done", Name: "Done?", Type: domain.ColumnTypeCheckbox},
		},
	}
	properties, _ := json.Marshal(map[string]any{"status": "s1", "done": true})
	rows := []domain.PageDoc{{ID: "row", Title: "Ship | it", Properties: properties}}
	markdown := RenderDatabaseMarkdown(database, rows)
	mustContain(t, markdown, "# Tasks")
	mustContain(t, markdown, "| Name | Type | Options |")
	mustContain(t, markdown, "| Status | select | Done |")
	mustContain(t, markdown, "| Title | Status | Done? |")
	mustContain(t, markdown, "| Ship \\| it | Done | true |")
}
