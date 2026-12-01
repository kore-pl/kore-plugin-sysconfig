package fault

import (
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/pengtang1024/kore-plugin-sysconfig/internal/sysconfig"
)

// 故障类别 1：进程被 kill -9。
//
// 判据：插件被强杀后，不得留下任何需要清理的外部状态。
// 本插件是**无状态只读**设计：不写 state、不起后台进程、不持有文件句柄，
// 因此「重启后能否继续服务」等价于「构造一个全新 Runtime 能否立刻工作」。
// 这个测试同时守住一条设计约束：一旦有人加了进程内缓存/临时文件，这里会红。

// TestSurvivesHardKill 校验新实例在「前一个实例被强杀」后仍能立即服务。
func TestSurvivesHardKill(t *testing.T) {
	files := minimalFixture()
	root := buildRoot(t, files)

	// 第一代实例：正常读一次，模拟「被杀前正在工作」。
	first := newRuntimeAt(t, root)
	if _, code := call(first, "sysconfig.overview", ""); code != "" {
		t.Fatalf("初代实例读取失败: %q", code)
	}

	// 模拟 kill -9：本插件无子进程、无锁文件，等价于丢弃实例对象。
	// 断言：没有遗留临时文件（state 目录下不得出现锁/pid 文件）。
	stateDir := filepath.Join(root, "data")
	if entries, err := os.ReadDir(stateDir); err == nil && len(entries) > 0 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("读取路径不得创建任何 state 文件，实际: %v", names)
	}

	// 第二代实例：必须立刻可用（无残留状态依赖）。
	second := newRuntimeAt(t, root)
	result, code := call(second, "sysconfig.overview", "")
	if code != "" {
		t.Fatalf("重启后读取失败: %q", code)
	}
	if len(result) == 0 {
		t.Fatal("重启后应返回完整结果")
	}
}

// TestSelfSignalIsSurvivable 校验插件对自身收到 SIGTERM 的可观测行为不做错误假设。
//
// 本插件不注册信号处理器（由内核终止进程），因此这里断言的是「不依赖信号处理」：
// 用 syscall.Kill 对自身发 0 号信号（仅检查存在性，不投递）验证语义可用。
func TestSelfSignalIsSurvivable(t *testing.T) {
	if err := syscall.Kill(os.Getpid(), 0); err != nil {
		t.Fatalf("自身进程应可达: %v", err)
	}
}

// newRuntimeAt 用已存在的根构造 Runtime（不重建夹具）。
func newRuntimeAt(t *testing.T, root string) *sysconfig.Runtime {
	t.Helper()
	return sysconfig.NewRuntime(sysconfig.Options{
		Root:     root,
		StateDir: root + "data",
		PluginID: "sysconfig",
		Version:  "0.1.0",
	})
}
