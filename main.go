package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"

	"github.com/egoist/mygo"
	"my-gotion/internal/adapters/mygoevents"
	"my-gotion/internal/adapters/workspaceregistry"
	"my-gotion/internal/bootstrap"
	"my-gotion/internal/logging"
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

// LogInfo describes the active log sink for the settings panel.
type LogInfo struct {
	Dir    string   `json:"dir"`
	Path   string   `json:"path"`
	Level  string   `json:"level"`
	Format string   `json:"format"`
	Levels []string `json:"levels"`
}

// LogEntry is one webview log record forwarded through the bridge.
type LogEntry struct {
	Level   string            `json:"level"`
	Scope   string            `json:"scope"`
	Message string            `json:"message"`
	Fields  map[string]string `json:"fields,omitempty"`
}

// LogService exposes the logger to the webview: level control, the file path,
// a way to open the folder, and forwarding for browser-side errors.
type LogService struct{}

func (LogService) Info() LogInfo {
	return LogInfo{
		Dir:    logging.Dir(),
		Path:   logging.Path(),
		Level:  logging.Level(),
		Format: logging.Format(),
		Levels: logging.Levels(),
	}
}

func (LogService) SetLevel(level string) error {
	if err := logging.SetLevel(level); err != nil {
		return err
	}
	logging.Component("settings").Info("log level changed", "level", logging.Level())
	return nil
}

func (LogService) Write(entry LogEntry) error {
	logging.Write(entry.Level, entry.Scope, entry.Message, entry.Fields)
	return nil
}

func (LogService) OpenFolder() error {
	dir := logging.Dir()
	if dir == "" {
		return fmt.Errorf("file logging is disabled; set MYGOTION_LOG_DIR to enable it")
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		cmd = exec.Command("open", dir)
	case "windows":
		cmd = exec.Command("explorer", dir)
	default:
		cmd = exec.Command("xdg-open", dir)
	}
	if err := cmd.Start(); err != nil {
		logging.Component("settings").Warn("could not open the log folder", "dir", dir, "error", err)
		return err
	}
	return nil
}

func main() {
	app := logging.Component("app")
	logDir := ""
	if dir, err := workspaceregistry.UserDataDir(); err == nil {
		logDir = filepath.Join(dir, "mygotion", "logs")
	}
	if err := logging.Setup(logging.Options{Dir: logDir, Console: true}); err != nil {
		app.Warn("file logging is unavailable", "error", err)
	}
	defer logging.Close()

	app.Info("application starting",
		"os", runtime.GOOS,
		"arch", runtime.GOARCH,
		"go", runtime.Version(),
		"log", logging.Path(),
	)

	dataDir := "data"

	// The composition root derives <baseDir>/pages, <baseDir>/databases,
	// <baseDir>/assets from the root, so it is `data/` — not `data/pages/`.
	workspaceSvc, err := bootstrap.Open(
		dataDir,
		filepath.Join(dataDir, "cache.db"),
		mygoevents.New(),
		workspaceregistry.New(),
	)
	if err != nil {
		app.Error("failed to initialize workspace service", "error", err)
		_ = logging.Close()
		os.Exit(1)
	}
	defer workspaceSvc.Close()

	mygo.Bind(AppService{})
	mygo.Bind(LogService{})
	mygo.Bind(workspaceSvc)

	mygo.App.WhenReady(func() {
		app.Info("window ready")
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
		app.Error("application exited with an error", "error", err)
		_ = logging.Close()
		os.Exit(1)
	}
	app.Info("application stopped")
}
