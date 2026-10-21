package export

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/google/uuid"
	"my-gotion/internal/domain"
)

func testPage(title, parentID string, sortOrder float64) domain.PageDoc {
	return domain.PageDoc{
		ID:        uuid.NewString(),
		ParentID:  parentID,
		Title:     title,
		SortOrder: sortOrder,
		CreatedAt: int64(sortOrder),
		UpdatedAt: int64(sortOrder),
		Blocks:    docJSONFrom(nil),
	}
}

func docJSONFrom(nodes []map[string]any) json.RawMessage {
	encoded, _ := json.Marshal(map[string]any{"type": "doc", "content": anySlice(nodes)})
	return encoded
}

func TestBuildPageTreeResolvesWorkspaceAndSubtree(t *testing.T) {
	root := testPage("Root", "", 1)
	child := testPage("Child", root.ID, 2)
	grand := testPage("Grand", child.ID, 3)
	sibling := testPage("Sibling", "", 4)
	trashed := testPage("Trashed", "", 5)
	trashed.TrashedAt = 123
	hidden := testPage("Hidden child", trashed.ID, 6)

	pages := []domain.PageDoc{root, child, grand, sibling, trashed, hidden}

	tree, err := domain.BuildPageTree(pages, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(tree) != 2 || tree[0].Doc.ID != root.ID || tree[1].Doc.ID != sibling.ID {
		t.Fatalf("workspace tree roots = %v", treeTitles(tree))
	}
	if len(tree[0].Children) != 1 || tree[0].Children[0].Doc.ID != child.ID {
		t.Fatalf("root children wrong: %v", treeTitles(tree[0].Children))
	}
	if len(tree[0].Children[0].Children) != 1 || tree[0].Children[0].Children[0].Doc.ID != grand.ID {
		t.Fatalf("grandchild missing")
	}

	subtree, err := domain.BuildPageTree(pages, child.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(subtree) != 1 || subtree[0].Doc.ID != child.ID || len(subtree[0].Children) != 1 {
		t.Fatalf("subtree wrong: %v", treeTitles(subtree))
	}

	if _, err := domain.BuildPageTree(pages, trashed.ID); err == nil {
		t.Fatal("exporting a trashed page must fail")
	}
}

func treeTitles(nodes []*domain.PageTree) []string {
	titles := make([]string, 0, len(nodes))
	for _, node := range nodes {
		titles = append(titles, node.Doc.Title)
	}
	return titles
}

func writeAsset(t *testing.T, baseDir, name string) {
	t.Helper()
	dir := filepath.Join(baseDir, "assets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, name), []byte("asset-bytes"), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestWriteMarkdownZipMirrorsTreeAndBundlesAssetsOnce(t *testing.T) {
	baseDir := t.TempDir()
	asset := strings.Repeat("56", 32) + ".png"
	writeAsset(t, baseDir, asset)

	root := testPage("Same", "", 1)
	child := testPage("Child", root.ID, 2)
	secondRoot := testPage("Same", "", 3)
	secondRoot.Cover = "http://127.0.0.1:1/assets/" + asset
	secondRoot.Blocks = docJSON(t,
		map[string]any{"type": "image", "attrs": map[string]any{"src": "/assets/" + asset, "alt": "x"}},
	)
	child.Blocks = docJSON(t,
		map[string]any{"type": "image", "attrs": map[string]any{"src": "/assets/" + asset, "alt": "y"}},
	)
	record := testPage("Row", "", 4)
	record.DatabaseID = uuid.NewString()

	databaseID := record.DatabaseID
	database := domain.DatabaseDoc{
		ID:        databaseID,
		Title:     "Tasks",
		Columns:   []domain.ColumnDef{{ID: "title", Name: "Name", Type: domain.ColumnTypeText}},
		RowIDs:    []string{record.ID},
		CreatedAt: 10,
		UpdatedAt: 10,
	}
	if err := os.MkdirAll(filepath.Join(baseDir, "databases"), 0o755); err != nil {
		t.Fatal(err)
	}
	rawDatabase, _ := json.Marshal(database)
	if err := os.WriteFile(filepath.Join(baseDir, "databases", database.ID+".json"), rawDatabase, 0o644); err != nil {
		t.Fatal(err)
	}

	var buffer bytes.Buffer
	var progressCalls int
	err := WriteMarkdownZip(&buffer, ZipOptions{
		BaseDir:   baseDir,
		Pages:     []domain.PageDoc{root, child, secondRoot, record},
		Databases: []domain.DatabaseDoc{database},
		Progress:  func(done, total int) { progressCalls++ },
	})
	if err != nil {
		t.Fatal(err)
	}
	if progressCalls == 0 {
		t.Fatal("progress callback was never called")
	}

	files := mustReadZip(t, buffer.Bytes())
	for _, name := range []string{
		"pages/Same.md",
		"pages/Same/Child.md",
		"pages/Same (1).md",
		"databases/Tasks.json",
		"databases/Tasks.md",
		"assets/" + asset,
	} {
		if _, ok := files[name]; !ok {
			t.Fatalf("zip is missing %s; entries: %v", name, keysOf(files))
		}
	}
	if strings.Contains(strings.Join(keysOf(files), ","), "Row") {
		t.Fatalf("database records must not appear in the page tree: %v", keysOf(files))
	}

	assetEntries := 0
	for name := range files {
		if strings.HasPrefix(name, "assets/") {
			assetEntries++
		}
	}
	if assetEntries != 1 {
		t.Fatalf("asset must be bundled once, got %d", assetEntries)
	}

	mustContain(t, files["pages/Same.md"], "---\nid: "+root.ID)
	mustContain(t, files["pages/Same/Child.md"], "../../assets/"+asset)
	mustContain(t, files["pages/Same (1).md"], "../assets/"+asset)
	mustContain(t, files["pages/Same (1).md"], "![x](../assets/"+asset+")")
	mustContain(t, files["databases/Tasks.md"], "# Tasks")
	mustContain(t, files["databases/Tasks.md"], "| Row |")
}

func keysOf(files map[string]string) []string {
	keys := make([]string, 0, len(files))
	for key := range files {
		keys = append(keys, key)
	}
	return keys
}

func TestWriteMarkdownZipSubtreeRoot(t *testing.T) {
	baseDir := t.TempDir()
	root := testPage("Root", "", 1)
	child := testPage("Child", root.ID, 2)
	other := testPage("Other", "", 3)

	var buffer bytes.Buffer
	if err := WriteMarkdownZip(&buffer, ZipOptions{
		BaseDir: baseDir,
		Pages:   []domain.PageDoc{root, child, other},
		RootID:  root.ID,
	}); err != nil {
		t.Fatal(err)
	}
	files := mustReadZip(t, buffer.Bytes())
	if _, ok := files["pages/Root.md"]; !ok {
		t.Fatalf("root page missing: %v", keysOf(files))
	}
	if _, ok := files["pages/Root/Child.md"]; !ok {
		t.Fatalf("child page missing: %v", keysOf(files))
	}
	if _, ok := files["pages/Other.md"]; ok {
		t.Fatalf("subtree export leaked a sibling page: %v", keysOf(files))
	}
}

func TestWriteMarkdownZipSanitizesHostileTitles(t *testing.T) {
	baseDir := t.TempDir()
	root := testPage("../../etc/passwd", "", 1)

	var buffer bytes.Buffer
	if err := WriteMarkdownZip(&buffer, ZipOptions{BaseDir: baseDir, Pages: []domain.PageDoc{root}}); err != nil {
		t.Fatal(err)
	}
	files := mustReadZip(t, buffer.Bytes())
	if len(files) != 1 {
		t.Fatalf("entries = %v", keysOf(files))
	}
	for name := range files {
		if !strings.HasPrefix(name, "pages/") || strings.Contains(name, "../") {
			t.Fatalf("unsafe zip entry %q", name)
		}
	}
}

func TestWriteMarkdownZipCancellation(t *testing.T) {
	baseDir := t.TempDir()
	root := testPage("Root", "", 1)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	var buffer bytes.Buffer
	err := WriteMarkdownZip(&buffer, ZipOptions{BaseDir: baseDir, Pages: []domain.PageDoc{root}, Context: ctx})
	if err == nil {
		t.Fatal("cancelled export must fail")
	}
}

func TestSanitizeFilename(t *testing.T) {
	cases := map[string]string{
		"a/b:c*d?":   "a_b_c_d_",
		"  ..dots..": "dots",
		"":           "Untitled",
		"!!!":        "!!!",
	}
	for input, want := range cases {
		if got := domain.SanitizeFilename(input); got != want {
			t.Errorf("domain.SanitizeFilename(%q) = %q, want %q", input, got, want)
		}
	}
}
