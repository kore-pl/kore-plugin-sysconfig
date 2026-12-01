package main

import (
	"log/slog"
	"os"
	"testing"

	"github.com/pengtang1024/kore-plugin-sysconfig/internal/sysconfig"
)

// readInfoJSON 读取本仓 info.json（main 包级测试用）。
func readInfoJSON() ([]byte, error) {
	return os.ReadFile("info.json")
}

// testLogger 返回丢弃输出的日志器，避免测试刷屏。
func testLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(os.NewFile(0, os.DevNull), &slog.HandlerOptions{Level: slog.LevelError}))
}

// newMainTestRuntime 构造一个指向空临时根的 Runtime（只测分发，不测采集内容）。
func newMainTestRuntime(t *testing.T) *sysconfig.Runtime {
	t.Helper()
	root := t.TempDir()
	return sysconfig.NewRuntime(sysconfig.Options{
		Root:     root + "/",
		StateDir: root + "/data",
		PluginID: "sysconfig",
		Version:  "0.1.0",
	})
}
