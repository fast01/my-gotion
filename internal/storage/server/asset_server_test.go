package server

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestAssetServer(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "assetserver-test-*")
	if err != nil {
		t.Fatal(err)
	}
	defer os.RemoveAll(tmpDir)

	testFile := filepath.Join(tmpDir, "test.txt")
	if err := os.WriteFile(testFile, []byte("asset server content test"), 0644); err != nil {
		t.Fatal(err)
	}

	srv, err := NewAssetServer(tmpDir)
	if err != nil {
		t.Fatalf("NewAssetServer failed: %v", err)
	}
	defer srv.Close()

	url := srv.BaseURL() + "test.txt"
	resp, err := http.Get(url)
	if err != nil {
		t.Fatalf("GET asset failed: %v", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		t.Fatalf("expected status 200, got %d", resp.StatusCode)
	}

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatal(err)
	}

	if string(body) != "asset server content test" {
		t.Errorf("expected body 'asset server content test', got '%s'", string(body))
	}

	cors := resp.Header.Get("Access-Control-Allow-Origin")
	if cors != "*" {
		t.Errorf("expected CORS header '*', got '%s'", cors)
	}
}
