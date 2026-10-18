package logging

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
)

// quietEnv isolates tests from a developer's shell settings.
func quietEnv(t *testing.T) {
	t.Helper()
	t.Setenv("MYGOTION_LOG_DIR", "")
	t.Setenv("MYGOTION_LOG_LEVEL", "")
	t.Setenv("MYGOTION_LOG_FORMAT", "")
	t.Setenv("MYGOTION_LOG_CONSOLE", "0")
}

func readLog(t *testing.T, dir string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatalf("read log: %v", err)
	}
	return string(data)
}

func TestSetupWritesFileAndFiltersLevels(t *testing.T) {
	quietEnv(t)
	dir := t.TempDir()
	if err := Setup(Options{Dir: dir, Console: false}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Close() })

	Component("unit").Debug("hidden debug line")
	Component("unit").Info("visible line", "answer", 42)

	logs := readLog(t, dir)
	if !strings.Contains(logs, "visible line") || !strings.Contains(logs, "component=unit") {
		t.Errorf("log = %q", logs)
	}
	if !strings.Contains(logs, "caller=logging_test.go:") {
		t.Errorf("log has no caller attribution: %q", logs)
	}
	if strings.Contains(logs, "hidden debug line") {
		t.Errorf("debug line leaked into an info-level log: %q", logs)
	}

	if Path() != filepath.Join(dir, fileName) {
		t.Errorf("Path = %q", Path())
	}
	if Dir() != dir {
		t.Errorf("Dir = %q", Dir())
	}
	if Level() != "info" {
		t.Errorf("Level = %q", Level())
	}
}

func TestSetLevelPersistsAndAppliesAfterRestart(t *testing.T) {
	quietEnv(t)
	dir := t.TempDir()
	if err := Setup(Options{Dir: dir, Console: false}); err != nil {
		t.Fatal(err)
	}
	if err := SetLevel("debug"); err != nil {
		t.Fatal(err)
	}
	if err := SetLevel("nope"); err == nil {
		t.Error("expected an error for an unknown level")
	}
	if Level() != "debug" {
		t.Errorf("Level = %q after a rejected change", Level())
	}
	_ = Close()

	if err := Setup(Options{Dir: dir, Console: false}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Close() })
	if Level() != "debug" {
		t.Errorf("Level = %q after restart", Level())
	}
	Component("unit").Debug("persisted debug line")
	if logs := readLog(t, dir); !strings.Contains(logs, "persisted debug line") {
		t.Errorf("persisted level did not apply: %q", logs)
	}
}

func TestRotationCapsBackups(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, fileName)
	writer, err := newRotatingFile(path, 120, 2)
	if err != nil {
		t.Fatal(err)
	}

	for i := range 20 {
		if _, err := fmt.Fprintf(writer, "%02d-abcdefghijklmnopqrstuvwxyz\n", i); err != nil {
			t.Fatal(err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	for _, name := range []string{fileName, fileName + ".1", fileName + ".2"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Errorf("%s missing: %v", name, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, fileName+".3")); !os.IsNotExist(err) {
		t.Errorf("rotation kept more than maxFiles backups: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "19-") {
		t.Errorf("active log should hold the newest record, got %q", data)
	}
}

func TestConcurrentWritesDoNotDropRecords(t *testing.T) {
	dir := t.TempDir()
	writer, err := newRotatingFile(filepath.Join(dir, fileName), 1<<20, 2)
	if err != nil {
		t.Fatal(err)
	}

	const workers, lines = 8, 50
	var wg sync.WaitGroup
	for worker := range workers {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()
			for line := range lines {
				if _, err := fmt.Fprintf(writer, "w%d-%d\n", worker, line); err != nil {
					t.Errorf("write: %v", err)
				}
			}
		}(worker)
	}
	wg.Wait()
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(filepath.Join(dir, fileName))
	if err != nil {
		t.Fatal(err)
	}
	records := strings.Count(string(data), "\n")
	if records != workers*lines {
		t.Errorf("records = %d, want %d", records, workers*lines)
	}
}

func TestSafeURLStripsSecrets(t *testing.T) {
	got := SafeURL("https://user:pass@dav.example.com/dav/?token=secret#frag")
	if got != "https://dav.example.com/dav/" {
		t.Errorf("SafeURL = %q", got)
	}
	if SafeURL("not a url") != "<invalid-url>" {
		t.Errorf("SafeURL accepted an invalid value")
	}
}

func TestConsoleOnlySetupSkipsTheFile(t *testing.T) {
	quietEnv(t)
	if err := Setup(Options{Dir: "", Console: false}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = Close() })
	if Dir() != "" || Path() != "" {
		t.Errorf("console-only setup reported dir=%q path=%q", Dir(), Path())
	}
	Component("unit").Info("console only")
}
