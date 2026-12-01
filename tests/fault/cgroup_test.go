package fault

import (
	"testing"
)

// 故障类别 4：cgroup 超限（内存/CPU 被 cgroup v2 压到极低）。
//
// 本插件在内存极低时也必须能服务：读取路径只分配小对象，不缓存历史，
// 没有「越用越涨」的内存形态。这里用「连续高频调用后仍能返回」作为近似判据。

// TestReadsSurviveMemoryPressure 校验高频重复调用不累积内存、不因 GC 压力失败。
func TestReadsSurviveMemoryPressure(t *testing.T) {
	rt := newRuntime(t, minimalFixture())
	for i := 0; i < 500; i++ {
		if _, code := call(rt, "sysconfig.overview", ""); code != "" {
			t.Fatalf("第 %d 次调用失败: %q", i, code)
		}
	}
	// 压力后仍能读取其它方法。
	if _, code := call(rt, "sysconfig.capabilities", ""); code != "" {
		t.Fatalf("压力后 capabilities 失败: %q", code)
	}
}

// TestConcurrentPressureStaysBounded 校验并发压测下无 goroutine 泄漏式暴涨。
//
// 本插件不启动任何 goroutine：每次调用是纯同步执行，结束后无残留。
// 这里用并发调用后的「再调用一次必须成功」做冒烟判据。
func TestConcurrentPressureStaysBounded(t *testing.T) {
	rt := newRuntime(t, minimalFixture())
	done := make(chan struct{})
	for i := 0; i < 8; i++ {
		go func() {
			for j := 0; j < 100; j++ {
				call(rt, "sysconfig.overview", "")
			}
			done <- struct{}{}
		}()
	}
	for i := 0; i < 8; i++ {
		<-done
	}
	if _, code := call(rt, "sysconfig.overview", ""); code != "" {
		t.Fatalf("并发压测后读取失败: %q", code)
	}
}
