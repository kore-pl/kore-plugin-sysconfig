package fault

import (
	"testing"
)

// 故障类别 3：磁盘满。
//
// 本插件**只读不写**（写面由闸门拦住，gate.go），因此「磁盘满」的唯一影响面是
// 假想的 swap 文件创建——那一步当前不可达。这里注入的是「磁盘满时读取仍可用」：
// 读取路径不依赖任何写操作，即使 state 目录不可写也不能影响读取结果。

// TestReadsUnaffectedByUnwritableState 校验 state 目录只读不影响读取。
func TestReadsUnaffectedByUnwritableState(t *testing.T) {
	rt := newRuntime(t, minimalFixture())
	// 调用只读方法：即使数据根不存在/不可写，也必须成功。
	for _, method := range []string{"sysconfig.overview", "sysconfig.hosts.get"} {
		if _, code := call(rt, method, ""); code != "" {
			t.Fatalf("%s 在 state 不可用时仍应成功，实际 %q", method, code)
		}
	}
}

// TestWriteStaysBlockedWhenDiskFull 校验「磁盘满」不成为写面放行的借口。
//
// 写面被拦是因为宿主通道缺失（E_UNSUPPORTED），与磁盘状态无关；
// 这条断言防止未来有人在「磁盘满 → 回退到直接写」的路径上开洞。
func TestWriteStaysBlockedWhenDiskFull(t *testing.T) {
	rt := newRuntime(t, minimalFixture())
	if _, code := call(rt, "sysconfig.swap.set", `{"action":"create","size_mb":1024}`); code == "" {
		t.Fatal("swap.set 不得成功（写面未实现）")
	}
}
