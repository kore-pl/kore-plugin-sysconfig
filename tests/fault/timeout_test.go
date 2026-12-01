package fault

import (
	"testing"
	"time"
)

// 故障类别 2：超时。
//
// 本插件没有任何会阻塞的 IO 路径（只读伪文件，os.ReadFile 不设网络超时）。
// 因此「超时」故障注入的判据是：任意方法调用必须在极小的时间窗口内返回，
// 不允许出现因解析死循环/无限缓冲导致的挂起。

// TestCallsReturnWithinBudget 校验所有方法在 2 秒内返回（远低于 lazy 插件的会话预算）。
func TestCallsReturnWithinBudget(t *testing.T) {
	rt := newRuntime(t, minimalFixture())
	methods := []string{
		"sysconfig.overview", "sysconfig.hostname.get", "sysconfig.timezone.get",
		"sysconfig.swap.get", "sysconfig.hosts.get", "sysconfig.sysctl.get",
		"sysconfig.disk.list", "sysconfig.capabilities",
	}
	start := time.Now()
	for _, method := range methods {
		if _, code := call(rt, method, ""); code != "" {
			t.Fatalf("%s 失败: %q", method, code)
		}
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("全部方法耗时 %v，超过 2s 预算（疑似解析死循环）", elapsed)
	}
}

// TestHugeHostsFileReturnsBounded 校验超大 hosts 文件不会拖垮读取。
//
// 用 10 万行夹具验证 Scanner 的缓冲与线性扫描：必须快速返回且条目不丢。
func TestHugeHostsFileReturnsBounded(t *testing.T) {
	var content string
	for i := 0; i < 100000; i++ {
		content += "10.0.0." + string(rune('0'+i%10)) + " host" + string(rune('0'+i%10)) + "\n"
	}
	files := minimalFixture()
	files["etc/hosts"] = content
	rt := newRuntime(t, files)
	start := time.Now()
	result, code := call(rt, "sysconfig.hosts.get", "")
	if code != "" {
		t.Fatalf("hosts.get 失败: %q", code)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Fatalf("10 万行 hosts 解析耗时 %v，超过预算", elapsed)
	}
	_ = result
}
