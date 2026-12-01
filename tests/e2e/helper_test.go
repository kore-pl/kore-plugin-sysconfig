package e2e

import (
	"testing"

	"github.com/pengtang1024/kore-plugin-sysconfig/internal/sysconfig"
)

// newE2ERuntime 用本机真实 /proc 构造 Runtime（e2e 只读真环境）。
//
// 判据：真机读取必须成功（本机是 Linux）；具体数值不做断言（不同机器不同），
// 只断言「结构完整、无错误、关键字段非空」。
func newE2ERuntime(t *testing.T) *sysconfig.Runtime {
	t.Helper()
	return sysconfig.NewRuntime(sysconfig.Options{
		Root:     "/",
		StateDir: t.TempDir(),
		PluginID: "sysconfig",
		Version:  "0.1.0",
	})
}
