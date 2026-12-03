package boundary

import (
	"sync"
	"testing"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// TestConcurrentCallsAreIsolated 校验并发调用同一 Runtime 不产生数据竞争或串味。
//
// 这是 race 门禁的目标用例：Runtime 无共享可变状态（只读 /proc + 局部变量），
// 因此并发读必须全部成功且互不污染。用 -race 跑时任何共享写都会被抓到。
func TestConcurrentCallsAreIsolated(t *testing.T) {
	rt := newRuntime(t, map[string]string{
		"proc/sys/kernel/hostname": "kore-test\n",
		"proc/uptime":              "100 200\n",
		"proc/meminfo":             "MemTotal: 1024 kB\nMemAvailable: 512 kB\n",
		"proc/loadavg":             "0.1 0.2 0.3 1/10 99\n",
		"proc/mounts":              "/dev/sda1 / ext4 rw 0 0\n",
		"proc/partitions":          "major minor #blocks name\n",
		"proc/cpuinfo":             "processor : 0\nmodel name : Test\n\n",
		"proc/swaps":               "Filename Type Size Used Priority\n",
		"etc/hosts":                "127.0.0.1 localhost\n",
	})

	const workers = 16
	const rounds = 20
	methods := []string{
		"sysconfig.overview", "sysconfig.hostname.get", "sysconfig.timezone.get",
		"sysconfig.swap.get", "sysconfig.hosts.get", "sysconfig.sysctl.get",
		"sysconfig.disk.list", "sysconfig.capabilities",
	}

	var wg sync.WaitGroup
	errs := make(chan string, workers*rounds)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < rounds; j++ {
				for _, method := range methods {
					if _, code := call(rt, method, ""); code != "" {
						errs <- method + ":" + code
						return
					}
				}
			}
		}()
	}
	wg.Wait()
	close(errs)
	for failure := range errs {
		t.Fatalf("并发调用失败: %s", failure)
	}
}

// TestConcurrentWriteAttemptsStayBlocked 校验并发写请求全部被拦截（不放行任何一条）。
func TestConcurrentWriteAttemptsStayBlocked(t *testing.T) {
	rt := newRuntime(t, map[string]string{"proc/uptime": "1 1\n"})
	var wg sync.WaitGroup
	codes := make(chan string, 64)
	for i := 0; i < 32; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, code := call(rt, "sysconfig.hostname.set", `{"hostname":"kore-host"}`)
			codes <- code
		}()
	}
	wg.Wait()
	close(codes)
	for code := range codes {
		if code != pluginapi.E_UNSUPPORTED && code != pluginapi.E_NEED_ROOT {
			t.Fatalf("并发写请求必须全部被拒绝（E_UNSUPPORTED/E_NEED_ROOT），实际 %q", code)
		}
	}
}
