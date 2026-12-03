package e2e

import (
	"encoding/json"
	"testing"

	"github.com/pengtang1024/kore-plugin-sysconfig/internal/sysconfig"
	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// call 调用方法。
func call(rt *sysconfig.Runtime, method string) (json.RawMessage, string) {
	result, perr := rt.Call(method, nil)
	if perr != nil {
		return nil, perr.Code
	}
	return result, ""
}

// TestRealOverview 校验真机概览读取成功且结构完整。
func TestRealOverview(t *testing.T) {
	if !isLinux() {
		t.Skip("e2e 只在 Linux 真机跑")
	}
	rt := newE2ERuntime(t)
	result, code := call(rt, "sysconfig.overview")
	if code != "" {
		t.Fatalf("overview 失败: %q", code)
	}
	var overview sysconfig.Overview
	if err := json.Unmarshal(result, &overview); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if overview.Host.Hostname == "" {
		t.Fatal("真机主机名不应为空")
	}
	if overview.Host.Kernel == "" {
		t.Fatal("真机内核版本不应为空")
	}
	if overview.CPU.Cores == 0 {
		t.Fatal("真机核数不应为 0")
	}
	if overview.Memory.TotalBytes == 0 {
		t.Fatal("真机内存不应为 0")
	}
	if overview.CollectedAt == "" {
		t.Fatal("采集时刻不应为空")
	}
}

// TestRealHosts 校验真机 /etc/hosts 读取成功。
func TestRealHosts(t *testing.T) {
	if !isLinux() {
		t.Skip("e2e 只在 Linux 真机跑")
	}
	rt := newE2ERuntime(t)
	result, code := call(rt, "sysconfig.hosts.get")
	if code != "" {
		t.Fatalf("hosts.get 失败: %q", code)
	}
	var hosts sysconfig.HostsResult
	if err := json.Unmarshal(result, &hosts); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	if hosts.Path != "/etc/hosts" {
		t.Fatalf("path=%q", hosts.Path)
	}
	// 真机 /etc/hosts 至少应有 localhost 条目（存在性而非数值断言）。
	if hosts.Total == 0 {
		t.Skip("本机 /etc/hosts 为空，跳过存在性断言")
	}
}

// TestRealSysctl 校验真机内核参数读取成功（含危险参数只读展示）。
func TestRealSysctl(t *testing.T) {
	if !isLinux() {
		t.Skip("e2e 只在 Linux 真机跑")
	}
	rt := newE2ERuntime(t)
	result, code := call(rt, "sysconfig.sysctl.get")
	if code != "" {
		t.Fatalf("sysctl.get 失败: %q", code)
	}
	var params sysconfig.SysctlResult
	if err := json.Unmarshal(result, &params); err != nil {
		t.Fatalf("解码失败: %v", err)
	}
	// net.ipv4.ip_forward 是真机必有的只读观测项。
	found := false
	for _, param := range params.Params {
		if param.Key == "net.ipv4.ip_forward" {
			found = true
			if param.Writable {
				t.Fatal("ip_forward 不得可写")
			}
		}
	}
	if !found {
		t.Fatal("观测项 net.ipv4.ip_forward 应在结果内")
	}
}

// TestRealWritesBlocked 校验真机上写方法也全部被拦（不因 root 而放行）。
//
// 这是关键断言：即使 kored 以 root 跑，插件进程自身也不应获得写能力，
// 写操作必须经内核受控通道——当前通道缺失，故 E_UNSUPPORTED。
func TestRealWritesBlocked(t *testing.T) {
	if !isLinux() {
		t.Skip("e2e 只在 Linux 真机跑")
	}
	rt := newE2ERuntime(t)
	for _, method := range []struct{ name, payload string }{
		{"sysconfig.hostname.set", `{"hostname":"kore-e2e"}`},
		{"sysconfig.sysctl.set", `{"key":"vm.swappiness","value":"10"}`},
	} {
		_, perr := rt.Call(method.name, []byte(method.payload))
		if perr == nil {
			t.Fatalf("%s 不得成功（写面未实现）", method.name)
		}
		if perr.Code != pluginapi.E_UNSUPPORTED && perr.Code != pluginapi.E_NEED_ROOT {
			t.Fatalf("%s 期望 E_UNSUPPORTED/E_NEED_ROOT，实际 %s", method.name, perr.Code)
		}
	}
}

// isLinux 报告是否 Linux 平台。
func isLinux() bool {
	return sysconfig.IsLinux()
}
