package main

import (
	"log"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"my-gotion/internal/storage"
)

// AppService handles application-level metadata and health checks.
type AppService struct{}

func (AppService) Ping() string {
	return "pong"
}

type SystemInfo struct {
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	GoVersion string `json:"goVersion"`
}

func (AppService) Info() SystemInfo {
	return SystemInfo{
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		GoVersion: runtime.Version(),
	}
}

func main() {
	dataDir := "data"

	// NewWorkspaceService treats baseDir as the workspace root and derives
	// <baseDir>/pages, <baseDir>/databases, <baseDir>/assets from it, so the
	// root is `data/` — not `data/pages/`.
	workspaceSvc, err := storage.NewWorkspaceService(dataDir, filepath.Join(dataDir, "cache.db"))
	if err != nil {
		log.Fatalf("failed to initialize workspace service: %v", err)
	}
	defer workspaceSvc.Close()

	mygo.Bind(AppService{})
	mygo.Bind(workspaceSvc)

	mygo.App.WhenReady(func() {
		mygo.NewWindow(mygo.WindowOptions{
			Title:           "MyGotion",
			Width:           1100,
			Height:          750,
			MinWidth:        800,
			MinHeight:       600,
			BackgroundColor: "light-dark(#ffffff, #191919)",
			StateKey:        "mygotion_main",
			URL:             "/",
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
