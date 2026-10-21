package export

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"my-gotion/internal/domain"
)

func TestRenderHTMLPageInlinesAssets(t *testing.T) {
	asset := strings.Repeat("ef", 32) + ".png"
	assetsDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(assetsDir, asset), []byte{0x89, 'P', 'N', 'G', 0x0d, 0x0a, 0x1a, 0x0a}, 0o644); err != nil {
		t.Fatal(err)
	}

	doc := domain.PageDoc{
		ID:    "22222222-2222-4222-8222-222222222222",
		Title: "Export <test> & more",
		Icon:  "📄",
		Blocks: docJSON(t,
			map[string]any{
				"type":    "heading",
				"attrs":   map[string]any{"level": 1},
				"content": anySlice([]map[string]any{textNode("Title")}),
			},
			paragraph(textNode("A "), textNode("bold", map[string]any{"type": "bold"}), textNode(" and "), textNode("link", map[string]any{"type": "link", "attrs": map[string]any{"href": "https://example.com"}})),
			paragraph(map[string]any{"type": "image", "attrs": map[string]any{"src": "http://127.0.0.1:1/assets/" + asset, "alt": "alt"}}),
			map[string]any{
				"type":    "callout",
				"attrs":   map[string]any{"icon": "💡", "color": "blue"},
				"content": anySlice([]map[string]any{paragraph(textNode("note"))}),
			},
			map[string]any{
				"type":  "toggle",
				"attrs": map[string]any{"open": false},
				"content": anySlice([]map[string]any{
					{"type": "toggleSummary", "content": anySlice([]map[string]any{textNode("Summary")})},
					{"type": "toggleContent", "content": anySlice([]map[string]any{paragraph(textNode("Body"))})},
				}),
			},
			map[string]any{
				"type": "table",
				"content": anySlice([]map[string]any{
					{"type": "tableRow", "content": anySlice([]map[string]any{
						{"type": "tableHeader", "content": anySlice([]map[string]any{paragraph(textNode("H"))})},
					})},
					{"type": "tableRow", "content": anySlice([]map[string]any{
						{"type": "tableCell", "content": anySlice([]map[string]any{paragraph(textNode("C"))})},
					})},
				}),
			},
			map[string]any{"type": "pageLink", "attrs": map[string]any{"id": "22222222-2222-4222-8222-222222222222", "title": "Self"}},
			paragraph(textNode("<script>alert(1)</script> &")),
		),
	}

	html, err := RenderHTMLPage(doc, HTMLOptions{InlineAssets: true, AssetsDir: assetsDir})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, html, "<!doctype html>")
	mustContain(t, html, "<title>Export &lt;test&gt; &amp; more</title>")
	mustContain(t, html, `<img src="data:image/png;base64,`)
	mustNotContain(t, html, "127.0.0.1:1/assets")
	mustContain(t, html, "<strong>bold</strong>")
	mustContain(t, html, `<a href="https://example.com"`)
	mustContain(t, html, `<div class="callout callout-blue">`)
	mustContain(t, html, "<details><summary>Summary</summary>")
	mustContain(t, html, "<table>")
	mustContain(t, html, `<a class="page-link" href="#page-22222222-2222-4222-8222-222222222222">Self</a>`)
	mustContain(t, html, "&lt;script&gt;alert(1)&lt;/script&gt; &amp;")
	mustContain(t, html, "<style>")
}

func TestRenderHTMLPageRelativeAssetsAndSections(t *testing.T) {
	asset := strings.Repeat("12", 32) + ".jpg"
	first := domain.PageDoc{
		ID:    "33333333-3333-4333-8333-333333333333",
		Title: "First",
		Blocks: docJSON(t,
			map[string]any{"type": "image", "attrs": map[string]any{"src": "/assets/" + asset, "alt": "a"}},
		),
	}
	second := domain.PageDoc{ID: "44444444-4444-4444-8444-444444444444", Title: "Second", Blocks: docJSON(t, paragraph(textNode("child")))}

	html, err := RenderHTMLDocument([]domain.PageDoc{first, second}, HTMLOptions{
		AssetPath: func(name string) (string, bool) { return "assets/" + name, true },
	})
	if err != nil {
		t.Fatal(err)
	}
	mustContain(t, html, `<img src="assets/`+asset+`"`)
	mustContain(t, html, `id="page-33333333-3333-4333-8333-333333333333"`)
	mustContain(t, html, `id="page-44444444-4444-4444-8444-444444444444"`)
	mustContain(t, html, "<title>First</title>")
}
