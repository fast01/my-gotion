package main

import (
	"testing"
)

func TestAppServicePing(t *testing.T) {
	app := AppService{}
	if got := app.Ping(); got != "pong" {
		t.Errorf("AppService.Ping() = %v, want pong", got)
	}
}

func TestAppServiceInfo(t *testing.T) {
	app := AppService{}
	info := app.Info()
	if info.OS == "" || info.Arch == "" || info.GoVersion == "" {
		t.Errorf("AppService.Info() returned empty fields: %+v", info)
	}
}
