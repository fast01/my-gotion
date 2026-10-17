package server

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// AssetServer serves local assets over loopback HTTP with CORS support.
type AssetServer struct {
	assetsDir  string
	server     *http.Server
	listener   net.Listener
	baseURL    string
	startMutex sync.Mutex
}

// NewAssetServer starts a background loopback HTTP server on an available port.
func NewAssetServer(assetsDir string) (*AssetServer, error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("failed to bind loopback listener: %w", err)
	}

	port := listener.Addr().(*net.TCPAddr).Port
	baseURL := fmt.Sprintf("http://127.0.0.1:%d/assets/", port)

	s := &AssetServer{
		assetsDir: assetsDir,
		listener:  listener,
		baseURL:   baseURL,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/assets/", s.handleAsset)

	s.server = &http.Server{
		Handler:      mux,
		ReadTimeout:  10 * time.Second,
		WriteTimeout: 30 * time.Second,
	}

	go func() {
		_ = s.server.Serve(listener)
	}()

	return s, nil
}

func (s *AssetServer) handleAsset(w http.ResponseWriter, r *http.Request) {
	// CORS headers
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, HEAD, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "*")

	if r.Method == http.MethodOptions {
		w.WriteHeader(http.StatusOK)
		return
	}

	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "Method Not Allowed", http.StatusMethodNotAllowed)
		return
	}

	// Clean filename and prevent traversal
	rawName := strings.TrimPrefix(r.URL.Path, "/assets/")
	cleanName := filepath.Base(rawName)
	if cleanName == "" || cleanName == "." || cleanName == "/" || strings.Contains(rawName, "..") {
		http.Error(w, "Bad Request", http.StatusBadRequest)
		return
	}

	filePath := filepath.Join(s.assetsDir, cleanName)
	http.ServeFile(w, r, filePath)
}

// BaseURL returns the URL prefix used to fetch assets.
func (s *AssetServer) BaseURL() string {
	return s.baseURL
}

// Close gracefully stops the HTTP server.
func (s *AssetServer) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return s.server.Shutdown(ctx)
}
