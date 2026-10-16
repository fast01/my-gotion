package main

import (
	"log"
	"runtime"

	"github.com/egoist/mygo"
)

// AppService handles application-level metadata and health checks.
type AppService struct{}

// Ping returns pong confirmation for IPC verification.
func (AppService) Ping() string {
	return "pong"
}

// SystemInfo provides host OS environment details.
type SystemInfo struct {
	OS        string `json:"os"`
	Arch      string `json:"arch"`
	GoVersion string `json:"goVersion"`
}

// Info returns host OS environment details.
func (AppService) Info() SystemInfo {
	return SystemInfo{
		OS:        runtime.GOOS,
		Arch:      runtime.GOARCH,
		GoVersion: runtime.Version(),
	}
}

func main() {
	mygo.Bind(AppService{})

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
