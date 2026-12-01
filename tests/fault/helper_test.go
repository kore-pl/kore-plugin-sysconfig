package fault

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/pengtang1024/kore-plugin-sysconfig/internal/sysconfig"
)

// buildRoot 建夹具根（同 boundary 包，各 package 不能共享测试辅助）。
func buildRoot(t *testing.T, files map[string]string) string {
	t.Helper()
	root := t.TempDir()
	for rel, content := range files {
		full := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatalf("建目录: %v", err)
		}
		if err := os.WriteFile(full, []byte(content), 0o644); err != nil {
			t.Fatalf("写文件: %v", err)
		}
	}
	return root + "/"
}

// newRuntime 构造 Runtime。
func newRuntime(t *testing.T, files map[string]string) *sysconfig.Runtime {
	t.Helper()
	root := buildRoot(t, files)
	return sysconfig.NewRuntime(sysconfig.Options{
		Root:     root,
		StateDir: root + "data",
		PluginID: "sysconfig",
		Version:  "0.1.0",
	})
}

// call 调用方法。
func call(rt *sysconfig.Runtime, method, params string) (json.RawMessage, string) {
	var raw json.RawMessage
	if params != "" {
		raw = json.RawMessage(params)
	}
	result, perr := rt.Call(method, raw)
	if perr != nil {
		return nil, perr.Code
	}
	return result, ""
}

// minimalFixture 是一套最小的可用夹具。
func minimalFixture() map[string]string {
	return map[string]string{
		"proc/sys/kernel/hostname":  "kore-test\n",
		"proc/sys/kernel/osrelease": "6.8.0\n",
		"proc/uptime":               "100 200\n",
		"proc/loadavg":              "0.1 0.2 0.3 1/10 99\n",
		"proc/meminfo":              "MemTotal: 1024 kB\nMemAvailable: 512 kB\n",
		"proc/mounts":               "/dev/sda1 / ext4 rw 0 0\n",
		"proc/partitions":           "major minor #blocks name\n",
		"proc/cpuinfo":              "processor : 0\nmodel name : Test CPU\n\n",
		"proc/swaps":                "Filename Type Size Used Priority\n",
		"etc/hosts":                 "127.0.0.1 localhost\n",
	}
}
