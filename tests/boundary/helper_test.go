package boundary

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/pengtang1024/kore-plugin-sysconfig/internal/sysconfig"
)

// buildRoot 建一个最小 /proc 夹具根，供边界用例注入畸形输入。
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

// newRuntime 用给定夹具建 Runtime。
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

// call 调用方法并返回原始结果与错误码。
func call(rt *sysconfig.Runtime, method string, params string) (json.RawMessage, string) {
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
