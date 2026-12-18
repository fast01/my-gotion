package main

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"

	"github.com/egoist/mygo"
	"my-gotion/internal/adapters/mygoevents"
	"my-gotion/internal/adapters/workspaceregistry"
	workspaceapp "my-gotion/internal/app"
	"my-gotion/internal/bootstrap"
	"my-gotion/internal/logging"
	"my-gotion/internal/ports"
)

var errStartupCanceled = errors.New("workspace recovery canceled")

type startupWorkspaceRegistry interface {
	ports.WorkspaceStore
	SaveWithBackup(ports.WorkspaceRegistry) error
}

// startupLifecycle lets shutdown abandon a picker but finish any in-flight writes.
type startupLifecycle struct {
	mu           sync.Mutex
	stopping     bool
	initializing bool
	done         chan struct{}
	once         sync.Once
}

func newStartupLifecycle() *startupLifecycle {
	return &startupLifecycle{done: make(chan struct{})}
}

func (s *startupLifecycle) begin() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stopping {
		return errStartupCanceled
	}
	s.initializing = true
	return nil
}

func (s *startupLifecycle) finish() { s.once.Do(func() { close(s.done) }) }

func (s *startupLifecycle) stop() <-chan struct{} {
	s.mu.Lock()
	s.stopping = true
	wait := s.initializing
	s.mu.Unlock()
	if !wait {
		s.finish()
	}
	return s.done
}

// recoverStartupWorkspace validates choices without modifying data or the original registry.
func recoverStartupWorkspace(reg ports.WorkspaceRegistry, problem error, choose func(error) (string, error)) (ports.WorkspaceRegistry, error) {
	active := -1
	for i, item := range reg.Items {
		if item.ID == reg.ActiveID {
			active = i
			break
		}
	}
	if active < 0 {
		return reg, fmt.Errorf("no active workspace to recover: %w", problem)
	}
	for {
		selected, err := choose(problem)
		if err != nil {
			return reg, err
		}
		if selected == "" {
			// Canceling the picker returns to the recovery prompt, not a silent exit.
			continue
		}
		selected, err = filepath.Abs(selected)
		if err != nil {
			problem = err
			continue
		}
		info, err := os.Stat(filepath.Join(selected, "pages"))
		if err != nil || !info.IsDir() {
			problem = fmt.Errorf("所选目录 %q 不是可用的工作区根目录，请选择包含 pages 子目录的目录", selected)
			continue
		}
		updated := reg
		updated.Items = append([]ports.WorkspaceEntry(nil), reg.Items...)
		for _, item := range updated.Items {
			if workspaceregistry.New().SamePath(item.Path, selected) {
				updated.ActiveID = item.ID
				return updated, nil
			}
		}
		updated.Items[active].Path = selected
		return updated, nil
	}
}

// chooseStartupDirectory runs on the startup goroutine after the native app is ready.
func chooseStartupDirectory(problem error) (string, error) {
	result, err := mygo.Dialog.Message(mygo.MessageOptions{
		Type:          mygo.MessageWarning,
		Title:         "MyGotion",
		Message:       "无法打开工作区，请重新选择目录",
		Detail:        problem.Error() + "\n\n请选择原工作区根目录（包含 pages 子目录）。取消目录选择后可以继续重选。",
		Buttons:       []string{"重新选择工作区…", "退出"},
		DefaultButton: 0,
		CancelButton:  1,
	})
	if err != nil {
		return "", err
	}
	if result.Button != 0 {
		return "", errStartupCanceled
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
		Title:       "选择 MyGotion 工作区",
		Message:     "请选择包含 pages 子目录的工作区根目录，而不是 pages 目录本身。",
		ButtonLabel: "使用此工作区",
		Directory:   true,
	})
	if err != nil || len(paths) == 0 {
		return "", err
	}
	return paths[0], nil
}

// openStartupWorkspace delays all workspace initialization until recovery succeeds.
func openStartupWorkspace(registry startupWorkspaceRegistry, choose func(error) (string, error), begin func() error) (*workspaceapp.WorkspaceService, error) {
	reg, err := registry.Load()
	if err != nil {
		return nil, err
	}
	dataDir, err := startupDataDir(reg)
	recovered := false
	if err != nil {
		reg, err = recoverStartupWorkspace(reg, err, choose)
		if err != nil {
			return nil, err
		}
		dataDir, err = startupDataDir(reg)
		if err != nil {
			return nil, err
		}
		recovered = true
	}
	if err := begin(); err != nil {
		return nil, err
	}
	if recovered {
		if err := registry.SaveWithBackup(reg); err != nil {
			return nil, fmt.Errorf("无法保存工作区位置（原配置已保留）: %w", err)
		}
	}
	return bootstrap.Open(dataDir, filepath.Join(dataDir, "cache.db"), mygoevents.New(), registry)
}

// runApplication keeps native recovery responsive before a workspace is opened.
func runApplication(registry startupWorkspaceRegistry, choose func(error) (string, error)) error {
	app := logging.Component("app")
	mygo.Bind(AppService{})
	mygo.Bind(LogService{})

	stopped := make(chan struct{})
	lifecycle := newStartupLifecycle()
	mygo.App.WhenReady(func() {
		go func() {
			workspaceSvc, err := openStartupWorkspace(registry, choose, lifecycle.begin)
			if err != nil {
				// A failed initialization owns no live service; do not wait on an error dialog.
				lifecycle.finish()
				if !errors.Is(err, errStartupCanceled) {
					app.Error("failed to open workspace", "error", err)
					mygo.Dialog.Error("无法打开工作区", err.Error())
				}
				mygo.App.Quit()
				return
			}
			defer lifecycle.finish()
			defer workspaceSvc.Close()
			select {
			case <-stopped:
				return
			default:
			}
			mygo.Bind(workspaceSvc)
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
			app.Info("window ready")
			<-stopped
		}()
	})

	err := mygo.App.Run()
	close(stopped)
	<-lifecycle.stop()
	return err
}
