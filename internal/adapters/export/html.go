package export

import (
	"encoding/base64"
	"fmt"
	"html"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"my-gotion/internal/domain"
)

// HTMLOptions configures standalone HTML rendering.
type HTMLOptions struct {
	// InlineAssets turns referenced images into data URIs so the document is a
	// single self-contained file. AssetsDir is the workspace assets folder.
	InlineAssets bool
	AssetsDir    string
	// AssetPath maps an asset file name to the URL written when assets are not
	// inlined. It returns false to keep the original source.
	AssetPath func(name string) (string, bool)
}

// RenderHTMLPage renders one page as a standalone HTML document.
func RenderHTMLPage(doc domain.PageDoc, opts HTMLOptions) (string, error) {
	return RenderHTMLDocument([]domain.PageDoc{doc}, opts)
}

// RenderHTMLDocument renders a page and its exported descendants as one
// self-contained HTML document. Sections are anchored per page so page links
// resolve inside the file.
func RenderHTMLDocument(pages []domain.PageDoc, opts HTMLOptions) (string, error) {
	if len(pages) == 0 {
		return "", fmt.Errorf("no pages to render")
	}
	r := &htmlRenderer{opts: opts}

	var body strings.Builder
	for _, page := range pages {
		doc, err := decodeDocument(page.Blocks)
		if err != nil {
			return "", fmt.Errorf("failed to render page %q: %w", page.Title, err)
		}
		body.WriteString(`<section class="page" id="page-` + html.EscapeString(page.ID) + `">` + "\n")
		body.WriteString(`<h1 class="page-title">`)
		if page.Icon != "" {
			body.WriteString(`<span class="page-icon">` + html.EscapeString(page.Icon) + `</span> `)
		}
		body.WriteString(html.EscapeString(page.Title))
		body.WriteString("</h1>\n")
		body.WriteString(r.blocks(documentContent(doc)))
		body.WriteString("\n</section>\n")
	}

	var out strings.Builder
	out.WriteString("<!doctype html>\n")
	out.WriteString(`<html lang="en">` + "\n<head>\n")
	out.WriteString(`<meta charset="utf-8">` + "\n")
	out.WriteString(`<meta name="viewport" content="width=device-width, initial-scale=1">` + "\n")
	out.WriteString("<title>" + html.EscapeString(pages[0].Title) + "</title>\n")
	out.WriteString("<style>\n" + htmlDocumentCSS + "</style>\n")
	out.WriteString("</head>\n<body>\n<main class=\"document\">\n")
	out.WriteString(body.String())
	out.WriteString("</main>\n</body>\n</html>\n")
	return out.String(), nil
}

const htmlDocumentCSS = `:root {
  color-scheme: light dark;
  --text: #37352f;
  --muted: #787774;
  --border: #e9e9e7;
  --code-bg: #f7f6f3;
  --callout-bg: #f7f6f3;
  --link: #2383e2;
}
@media (prefers-color-scheme: dark) {
  :root {
    --text: #d4d4d4;
    --muted: #9b9b9b;
    --border: #3f3f3f;
    --code-bg: #252525;
    --callout-bg: #252525;
    --link: #6cb6ff;
  }
  body { background: #191919; }
}
* { box-sizing: border-box; }
body {
  margin: 0;
  background: #ffffff;
  color: var(--text);
  font-family: ui-sans-serif, -apple-system, BlinkMacSystemFont, "Segoe UI", Helvetica, Arial, sans-serif;
  line-height: 1.6;
  -webkit-font-smoothing: antialiased;
}
.document { max-width: 760px; margin: 0 auto; padding: 48px 24px 96px; }
.page + .page { margin-top: 72px; padding-top: 32px; border-top: 1px solid var(--border); }
h1, h2, h3, h4, h5, h6 { line-height: 1.25; margin: 1.6em 0 0.5em; font-weight: 650; }
.page-title { margin-top: 0; font-size: 2.4em; }
.page-icon { margin-right: 0.2em; }
p { margin: 0.5em 0; }
a { color: var(--link); text-decoration: underline; text-underline-offset: 2px; }
code {
  background: var(--code-bg);
  border-radius: 4px;
  padding: 0.15em 0.35em;
  font-family: ui-monospace, SFMono-Regular, Menlo, Consolas, monospace;
  font-size: 0.9em;
}
pre { background: var(--code-bg); border-radius: 8px; padding: 16px; overflow-x: auto; }
pre code { background: none; padding: 0; }
blockquote { margin: 1em 0; padding-left: 16px; border-left: 3px solid var(--border); color: var(--muted); }
hr { border: 0; border-top: 1px solid var(--border); margin: 2em 0; }
img { max-width: 100%; height: auto; border-radius: 6px; }
table { border-collapse: collapse; width: 100%; margin: 1em 0; }
th, td { border: 1px solid var(--border); padding: 8px 10px; text-align: left; vertical-align: top; }
th { background: var(--callout-bg); font-weight: 600; }
ul, ol { padding-left: 1.6em; margin: 0.5em 0; }
li > p { margin: 0.15em 0; }
.task-list { list-style: none; padding-left: 1.2em; }
.task-item { list-style: none; }
.task-item input { margin-right: 0.5em; }
.callout { display: flex; gap: 12px; background: var(--callout-bg); border: 1px solid var(--border); border-radius: 8px; padding: 16px; margin: 1em 0; }
.callout-icon { flex: none; font-size: 1.2em; line-height: 1.4; }
.callout-body { min-width: 0; flex: 1; }
.callout-blue { background: rgba(35, 131, 226, 0.08); border-color: rgba(35, 131, 226, 0.28); }
.callout-green { background: rgba(26, 158, 95, 0.09); border-color: rgba(26, 158, 95, 0.28); }
.callout-amber { background: rgba(204, 139, 30, 0.1); border-color: rgba(204, 139, 30, 0.3); }
.callout-red { background: rgba(212, 67, 51, 0.08); border-color: rgba(212, 67, 51, 0.28); }
details { margin: 1em 0; border: 1px solid var(--border); border-radius: 8px; padding: 8px 14px; }
summary { cursor: pointer; font-weight: 600; }
.columns { display: flex; gap: 24px; align-items: flex-start; margin: 1em 0; }
.column { flex: 1; min-width: 0; }
.math-inline, .math-block { font-family: "Latin Modern Math", "STIX Two Math", Cambria Math, serif; }
.math-block { display: block; text-align: center; margin: 1em 0; }
.mermaid { white-space: pre; }
.page-link { background: rgba(35, 131, 226, 0.1); border-radius: 3px; padding: 0 3px; text-decoration: none; }
.mention { background: rgba(35, 131, 226, 0.1); border-radius: 3px; padding: 0 3px; }
.media { margin: 1em 0; }
@media (max-width: 640px) {
  .columns { flex-direction: column; }
  .document { padding: 24px 16px 64px; }
}
`

type htmlRenderer struct {
	opts HTMLOptions
}

func (r *htmlRenderer) blocks(nodes []map[string]any) string {
	var b strings.Builder
	for _, node := range nodes {
		b.WriteString(r.block(node))
		b.WriteString("\n")
	}
	return b.String()
}

func (r *htmlRenderer) block(node map[string]any) string {
	switch nodeType(node) {
	case "doc":
		return r.blocks(documentContent(node))
	case "paragraph":
		return "<p>" + r.inlineChildren(node) + "</p>"
	case "heading":
		level := int(attrFloat(node, "level", 1))
		if level < 1 {
			level = 1
		}
		if level > 6 {
			level = 6
		}
		return "<h" + strconv.Itoa(level) + ">" + r.inlineChildren(node) + "</h" + strconv.Itoa(level) + ">"
	case "bulletList":
		return "<ul>\n" + r.listItems(node) + "</ul>"
	case "orderedList":
		start := int(attrFloat(node, "start", 1))
		attr := ""
		if start > 1 {
			attr = ` start="` + strconv.Itoa(start) + `"`
		}
		return "<ol" + attr + ">\n" + r.listItems(node) + "</ol>"
	case "taskList":
		return `<ul class="task-list">` + "\n" + r.listItems(node) + "</ul>"
	case "listItem":
		return "<li>" + r.blocks(childNodes(node)) + "</li>"
	case "codeBlock":
		language := attrString(node, "language")
		class := ""
		if language != "" {
			class = ` class="language-` + html.EscapeString(language) + `"`
		}
		return "<pre><code" + class + ">" + html.EscapeString(nodeText(node)) + "</code></pre>"
	case "blockquote":
		return "<blockquote>\n" + r.blocks(childNodes(node)) + "</blockquote>"
	case "callout":
		color := attrString(node, "color")
		if color == "" {
			color = "default"
		}
		icon := attrString(node, "icon")
		return `<div class="callout callout-` + html.EscapeString(color) + `">` +
			`<div class="callout-icon">` + html.EscapeString(icon) + `</div>` +
			`<div class="callout-body">` + r.blocks(childNodes(node)) + `</div></div>`
	case "horizontalRule":
		return "<hr>"
	case "image":
		return r.image(node)
	case "table":
		return r.table(node)
	case "toggle":
		return r.toggle(node)
	case "pageLink":
		return r.pageLink(node)
	case "mention":
		return `<span class="mention">@` + html.EscapeString(mentionLabel(node)) + `</span>`
	case "mathBlock":
		return `<div class="math-block">` + html.EscapeString(attrString(node, "latex")) + `</div>`
	case "mathInline":
		return `<span class="math-inline">` + html.EscapeString(attrString(node, "latex")) + `</span>`
	case "mermaid":
		return `<pre class="mermaid">` + html.EscapeString(attrString(node, "code")) + `</pre>`
	case "columnList":
		return `<div class="columns">` + r.blocks(childNodes(node)) + `</div>`
	case "column":
		return `<div class="column">` + r.blocks(childNodes(node)) + `</div>`
	case "embed", "bookmark", "pdf", "video", "audio":
		return `<p class="media">` + mediaLinkHTML(node) + `</p>`
	case "toggleSummary":
		return r.inlineChildren(node)
	default:
		if children := childNodes(node); len(children) > 0 {
			return r.blocks(children)
		}
		return "<p>" + html.EscapeString(textContent(node)) + "</p>"
	}
}

func (r *htmlRenderer) inlineChildren(node map[string]any) string {
	var b strings.Builder
	for _, child := range childNodes(node) {
		b.WriteString(r.inline(child))
	}
	return b.String()
}

func (r *htmlRenderer) inline(node map[string]any) string {
	switch nodeType(node) {
	case "text":
		return r.text(node)
	case "hardBreak":
		return "<br>"
	case "image":
		return r.image(node)
	case "pageLink":
		return r.pageLink(node)
	case "mention":
		return `<span class="mention">@` + html.EscapeString(mentionLabel(node)) + `</span>`
	case "mathInline":
		return `<span class="math-inline">` + html.EscapeString(attrString(node, "latex")) + `</span>`
	default:
		if children := childNodes(node); len(children) > 0 {
			var b strings.Builder
			for _, child := range children {
				b.WriteString(r.inline(child))
			}
			return b.String()
		}
		return html.EscapeString(textContent(node))
	}
}

func (r *htmlRenderer) text(node map[string]any) string {
	text, _ := node["text"].(string)
	if text == "" {
		return ""
	}
	marks := marksOf(node)
	if hasMark(marks, "code") {
		text = "<code>" + html.EscapeString(text) + "</code>"
	} else {
		text = html.EscapeString(text)
	}
	if hasMark(marks, "bold") {
		text = "<strong>" + text + "</strong>"
	}
	if hasMark(marks, "italic") {
		text = "<em>" + text + "</em>"
	}
	if hasMark(marks, "strike") {
		text = "<s>" + text + "</s>"
	}
	if hasMark(marks, "underline") {
		text = "<u>" + text + "</u>"
	}
	if hasMark(marks, "highlight") {
		text = "<mark>" + text + "</mark>"
	}
	if href := markAttr(marks, "link", "href"); href != "" {
		text = `<a href="` + html.EscapeString(href) + `" rel="noopener noreferrer">` + text + `</a>`
	}
	return text
}

func (r *htmlRenderer) listItems(node map[string]any) string {
	var b strings.Builder
	for _, item := range childNodes(node) {
		task := nodeType(node) == "taskList"
		b.WriteString("<li>")
		if task {
			if attrBool(item, "checked", false) {
				b.WriteString(`<input type="checkbox" disabled checked> `)
			} else {
				b.WriteString(`<input type="checkbox" disabled> `)
			}
		}
		b.WriteString(r.blocks(childNodes(item)))
		b.WriteString("</li>\n")
	}
	return b.String()
}

func (r *htmlRenderer) image(node map[string]any) string {
	src := r.imageSrc(attrString(node, "src"))
	alt := attrString(node, "alt")
	if alt == "" {
		alt = textContent(node)
	}
	out := `<img src="` + html.EscapeString(src) + `" alt="` + html.EscapeString(alt) + `"`
	if title := attrString(node, "title"); title != "" {
		out += ` title="` + html.EscapeString(title) + `"`
	}
	return out + ">"
}

func (r *htmlRenderer) imageSrc(src string) string {
	name, ok := assetName(src)
	if !ok {
		return src
	}
	if r.opts.InlineAssets && r.opts.AssetsDir != "" {
		data, err := os.ReadFile(filepath.Join(r.opts.AssetsDir, name))
		if err == nil {
			contentType := mime.TypeByExtension(filepath.Ext(name))
			if contentType == "" {
				contentType = http.DetectContentType(data)
			}
			return "data:" + contentType + ";base64," + base64.StdEncoding.EncodeToString(data)
		}
	}
	if r.opts.AssetPath != nil {
		if replacement, ok := r.opts.AssetPath(name); ok {
			return replacement
		}
	}
	return src
}

func (r *htmlRenderer) pageLink(node map[string]any) string {
	title := attrString(node, "title")
	if title == "" {
		title = "Untitled"
	}
	id := attrString(node, "id")
	if id == "" {
		return `<span class="page-link">` + html.EscapeString(title) + `</span>`
	}
	return `<a class="page-link" href="#page-` + html.EscapeString(id) + `">` + html.EscapeString(title) + `</a>`
}

func (r *htmlRenderer) table(node map[string]any) string {
	rows := childNodes(node)
	if len(rows) == 0 {
		return ""
	}

	var b strings.Builder
	b.WriteString("<table>\n")

	bodyRows := rows
	if rowHasHeader(rows[0]) {
		b.WriteString("<thead>\n")
		b.WriteString(r.tableRow(rows[0], true))
		b.WriteString("</thead>\n")
		bodyRows = rows[1:]
	}
	if len(bodyRows) > 0 {
		b.WriteString("<tbody>\n")
		for _, row := range bodyRows {
			b.WriteString(r.tableRow(row, false))
		}
		b.WriteString("</tbody>\n")
	}
	b.WriteString("</table>")
	return b.String()
}

func rowHasHeader(row map[string]any) bool {
	for _, cell := range childNodes(row) {
		if nodeType(cell) == "tableHeader" {
			return true
		}
	}
	return false
}

func (r *htmlRenderer) tableRow(row map[string]any, header bool) string {
	var b strings.Builder
	b.WriteString("<tr>")
	for _, cell := range childNodes(row) {
		tag := "td"
		if header || nodeType(cell) == "tableHeader" {
			tag = "th"
		}
		attrs := ""
		if colspan := int(attrFloat(cell, "colspan", 1)); colspan > 1 {
			attrs += ` colspan="` + strconv.Itoa(colspan) + `"`
		}
		if rowspan := int(attrFloat(cell, "rowspan", 1)); rowspan > 1 {
			attrs += ` rowspan="` + strconv.Itoa(rowspan) + `"`
		}
		b.WriteString("<" + tag + attrs + ">" + r.blocks(childNodes(cell)) + "</" + tag + ">")
	}
	b.WriteString("</tr>\n")
	return b.String()
}

func (r *htmlRenderer) toggle(node map[string]any) string {
	var summary string
	var body []map[string]any
	for _, child := range childNodes(node) {
		if nodeType(child) == "toggleSummary" {
			summary = r.inlineChildren(child)
			continue
		}
		body = append(body, child)
	}
	open := ""
	if attrBool(node, "open", true) {
		open = " open"
	}
	return "<details" + open + "><summary>" + summary + "</summary>\n" +
		r.blocks(body) + "</details>"
}

func mentionLabel(node map[string]any) string {
	label := attrString(node, "label")
	if label == "" {
		label = attrString(node, "id")
	}
	return label
}

func mediaLinkHTML(node map[string]any) string {
	src := attrString(node, "src")
	if src == "" {
		src = attrString(node, "url")
	}
	if src == "" {
		return html.EscapeString(textContent(node))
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
	out := `<a href="` + html.EscapeString(src) + `" rel="noopener noreferrer">` + html.EscapeString(label) + `</a>`
	if description := attrString(node, "description"); description != "" {
		out += " — " + html.EscapeString(description)
	}
	return out
}
