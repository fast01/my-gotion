package export

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"io"
	"strings"
	"testing"
)

func textNode(text string, marks ...map[string]any) map[string]any {
	node := map[string]any{"type": "text", "text": text}
	if len(marks) > 0 {
		values := make([]any, len(marks))
		for i, mark := range marks {
			values[i] = mark
		}
		node["marks"] = values
	}
	return node
}

func paragraph(children ...map[string]any) map[string]any {
	return map[string]any{"type": "paragraph", "content": anySlice(children)}
}

func docJSON(t *testing.T, nodes ...map[string]any) json.RawMessage {
	t.Helper()
	encoded, err := json.Marshal(map[string]any{"type": "doc", "content": anySlice(nodes)})
	if err != nil {
		t.Fatalf("failed to encode test document: %v", err)
	}
	return encoded
}

func mustRenderMarkdown(t *testing.T, blocks json.RawMessage) string {
	t.Helper()
	markdown, err := RenderMarkdown(blocks, MarkdownOptions{})
	if err != nil {
		t.Fatalf("RenderMarkdown failed: %v", err)
	}
	return markdown
}

func mustReadZip(t *testing.T, data []byte) map[string]string {
	t.Helper()
	reader, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatalf("zip is not readable: %v", err)
	}
	files := make(map[string]string, len(reader.File))
	for _, entry := range reader.File {
		if entry.FileInfo().IsDir() {
			continue
		}
		source, err := entry.Open()
		if err != nil {
			t.Fatalf("failed to open %s: %v", entry.Name, err)
		}
		content, err := io.ReadAll(source)
		source.Close()
		if err != nil {
			t.Fatalf("failed to read %s: %v", entry.Name, err)
		}
		files[entry.Name] = string(content)
	}
	return files
}

func mustContain(t *testing.T, haystack, needle string) {
	t.Helper()
	if !strings.Contains(haystack, needle) {
		t.Fatalf("expected output to contain %q, got:\n%s", needle, haystack)
	}
}

func mustNotContain(t *testing.T, haystack, needle string) {
	t.Helper()
	if strings.Contains(haystack, needle) {
		t.Fatalf("expected output not to contain %q, got:\n%s", needle, haystack)
	}
}
