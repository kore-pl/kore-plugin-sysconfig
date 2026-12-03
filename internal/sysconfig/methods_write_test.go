package sysconfig

import (
	"strings"
	"testing"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// 本文件是写方法的**行为断言**，核心是两条：
//  1. 非法参数必须回 E_INVALID（用户改参数就能修），且发生在通道判定之前；
//  2. 合法参数回 E_UNSUPPORTED（宿主缺通道，升级才能修），**绝不返回成功**。
//
// 第 2 条是 G-31 / ADR-0023 的可执行判据：本插件在写面未实现时，
// 任何写请求都不得产生 ok 结果。

// expectInvalid 断言方法回 E_INVALID 且消息含指定片段。
func expectInvalid(t *testing.T, rt *Runtime, method, params, fragment string) {
	t.Helper()
	_, perr := rt.Call(method, []byte(params))
	if perr == nil {
		t.Fatalf("%s(%s) 应被拒绝", method, params)
	}
	if perr.Code != pluginapi.E_INVALID {
		t.Fatalf("%s(%s) 期望 E_INVALID，实际 %s: %s", method, params, perr.Code, perr.Message)
	}
	if !strings.Contains(perr.Message, fragment) {
		t.Fatalf("%s(%s) 消息 %q 未包含 %q", method, params, perr.Message, fragment)
	}
}

// expectUnsupported 断言方法回 E_UNSUPPORTED（合法参数但缺通道）。
func expectUnsupported(t *testing.T, rt *Runtime, method, params string) {
	t.Helper()
	_, perr := rt.Call(method, []byte(params))
	if perr == nil {
		t.Fatalf("%s(%s) 不得返回成功（写面未实现，禁止伪成功）", method, params)
	}
	// 无通道时按层分叉：协议/实现层未接线 → E_UNSUPPORTED；已接线但缺通道 → E_NEED_ROOT。
	if perr.Code != pluginapi.E_UNSUPPORTED && perr.Code != pluginapi.E_NEED_ROOT {
		t.Fatalf("%s(%s) 期望 E_UNSUPPORTED/E_NEED_ROOT，实际 %s: %s", method, params, perr.Code, perr.Message)
	}
	if perr.Message == "" {
		t.Fatalf("%s(%s) 必须给出可读原因", method, params)
	}
}

// TestHostnameSetValidation 校验参数错误与通道缺失的区分。
func TestHostnameSetValidation(t *testing.T) {
	rt := newTestRuntime(t, nil)
	expectInvalid(t, rt, "sysconfig.hostname.set", `{"hostname":""}`, "不能为空")
	expectInvalid(t, rt, "sysconfig.hostname.set", `{"hostname":"bad name"}`, "只能包含字母")
	expectInvalid(t, rt, "sysconfig.hostname.set", `{"hostname":"a.b.c"}`, "不能含点")
	expectInvalid(t, rt, "sysconfig.hostname.set", `{"hostname":123}`, "写成字符串")
	expectInvalid(t, rt, "sysconfig.hostname.set", `[]`, "必须是 JSON 对象")
	// 合法参数 → 通道缺失
	expectUnsupported(t, rt, "sysconfig.hostname.set", `{"hostname":"kore-host"}`)
}

// TestTimezoneSetValidation 校验时区白名单。
func TestTimezoneSetValidation(t *testing.T) {
	rt := newTestRuntime(t, nil)
	expectInvalid(t, rt, "sysconfig.timezone.set", `{"timezone":""}`, "不能为空")
	expectInvalid(t, rt, "sysconfig.timezone.set", `{"timezone":"Mars/Olympus"}`, "不在允许列表")
	expectInvalid(t, rt, "sysconfig.timezone.set", `{"timezone":"../../etc/passwd"}`, "不在允许列表")
	expectUnsupported(t, rt, "sysconfig.timezone.set", `{"timezone":"Asia/Shanghai"}`)
}

// TestSwapSetValidation 校验 action 与大小/路径。
func TestSwapSetValidation(t *testing.T) {
	rt := newTestRuntime(t, nil)
	// {} 属零参数：先判通道。
	expectUnsupported(t, rt, "sysconfig.swap.set", `{}`)
	expectInvalid(t, rt, "sysconfig.swap.set", `{"action":"explode"}`, "合法动作")
	// create：大小与路径
	expectInvalid(t, rt, "sysconfig.swap.set", `{"action":"create"}`, "必须是正整数")
	expectInvalid(t, rt, "sysconfig.swap.set", `{"action":"create","size_mb":0}`, "必须是正整数")
	expectInvalid(t, rt, "sysconfig.swap.set", `{"action":"create","size_mb":32}`, "最小 64 MB")
	expectInvalid(t, rt, "sysconfig.swap.set", `{"action":"create","size_mb":4096}`, "最大")
	expectInvalid(t, rt, "sysconfig.swap.set",
		`{"action":"create","size_mb":1024,"path":"/etc/swapfile"}`, "插件数据目录")
	expectInvalid(t, rt, "sysconfig.swap.set",
		`{"action":"create","size_mb":1024,"path":"../../evil"}`, "不能包含 ..")
	expectUnsupported(t, rt, "sysconfig.swap.set", `{"action":"create","size_mb":1024}`)
	// enable/disable/remove 需要 path
	expectInvalid(t, rt, "sysconfig.swap.set", `{"action":"enable"}`, "不能为空")
	// disable / remove 同样必须给 path（只按路径操作，不按"全部 swap"批量动）。
	expectUnsupported(t, rt, "sysconfig.swap.set", `{"action":"disable","path":"swapfile"}`)
}

// TestHostsSetValidation 校验条目逐项校验。
func TestHostsSetValidation(t *testing.T) {
	rt := newTestRuntime(t, nil)
	// {} 属零参数：先判通道。
	expectUnsupported(t, rt, "sysconfig.hosts.set", `{}`)
	expectInvalid(t, rt, "sysconfig.hosts.set", `{"entries":"nope"}`, "需为条目数组")
	expectInvalid(t, rt, "sysconfig.hosts.set",
		`{"entries":[{"ip":"not-an-ip","hostnames":["a"]}]}`, "IP 地址不合法")
	expectInvalid(t, rt, "sysconfig.hosts.set",
		`{"entries":[{"ip":"1.1.1.1","hostnames":[]}]}`, "至少需要一个主机名")
	expectInvalid(t, rt, "sysconfig.hosts.set",
		`{"entries":[{"ip":"1.1.1.1","hostnames":["bad host"]}]}`, "只能包含字母")
	expectInvalid(t, rt, "sysconfig.hosts.set",
		`{"entries":[{"ip":"1.1.1.1","hostnames":["a"],"comment":"`+strings.Repeat("x", 300)+`"}]}`, "注释不能超过")
	// 合法条目（IPv4 + IPv6）→ 通道缺失
	expectUnsupported(t, rt, "sysconfig.hosts.set",
		`{"entries":[{"ip":"10.0.0.5","hostnames":["db.internal","db"]},{"ip":"::1","hostnames":["ip6-localhost"]}]}`)
}

// TestSysctlSetValidation 校验白名单与危险参数拒绝。
func TestSysctlSetValidation(t *testing.T) {
	rt := newTestRuntime(t, nil)
	// 危险族必须被拒（这是本插件最重要的安全断言）。
	for _, dangerous := range []string{
		"kernel.core_pattern", "kernel.kptr_restrict", "kernel.modprobe",
		"vm.overcommit_memory", "net.ipv4.ip_forward", "net.ipv4.conf.all.route_localnet",
	} {
		expectInvalid(t, rt, "sysconfig.sysctl.set",
			`{"key":"`+dangerous+`","value":"1"}`, "不在可写白名单")
	}
	expectInvalid(t, rt, "sysconfig.sysctl.set", `{"key":"vm.swappiness","value":"999"}`, "0–100")
	expectInvalid(t, rt, "sysconfig.sysctl.set", `{"key":"","value":"1"}`, "不在可写白名单")
	expectUnsupported(t, rt, "sysconfig.sysctl.set", `{"key":"vm.swappiness","value":"10"}`)
	expectUnsupported(t, rt, "sysconfig.sysctl.set", `{"key":"net.core.somaxconn","value":"8192"}`)
}

// TestSysctlPersistValidation 校验批量持久化的逐项校验与去重。
func TestSysctlPersistValidation(t *testing.T) {
	rt := newTestRuntime(t, nil)
	// {} 属零参数：先判通道。
	expectUnsupported(t, rt, "sysconfig.sysctl.persist", `{}`)
	expectInvalid(t, rt, "sysconfig.sysctl.persist", `{"items":[]}`, "不能为空")
	expectInvalid(t, rt, "sysconfig.sysctl.persist",
		`{"items":[{"key":"kernel.core_pattern","value":"x"}]}`, "不在可写白名单")
	expectInvalid(t, rt, "sysconfig.sysctl.persist",
		`{"items":[{"key":"vm.swappiness","value":"10"},{"key":"vm.swappiness","value":"20"}]}`, "重复")
	expectUnsupported(t, rt, "sysconfig.sysctl.persist",
		`{"items":[{"key":"vm.swappiness","value":"10"},{"key":"net.core.somaxconn","value":"8192"}]}`)
}

// TestDiskMountValidation 校验设备与挂载点。
func TestDiskMountValidation(t *testing.T) {
	rt := newTestRuntime(t, nil)
	// {} 属零参数：先判通道。
	expectUnsupported(t, rt, "sysconfig.disk.mount", `{}`)
	expectInvalid(t, rt, "sysconfig.disk.mount", `{"device":"sdb1"}`, "必须以 /dev/ 开头")
	expectInvalid(t, rt, "sysconfig.disk.mount", `{"device":"/dev/sdb1"}`, "挂载点不能为空")
	expectInvalid(t, rt, "sysconfig.disk.mount", `{"device":"/dev/sdb1","mount_point":"rel"}`, "必须是绝对路径")
	expectInvalid(t, rt, "sysconfig.disk.mount", `{"device":"/dev/sdb1","mount_point":"/"}`, "不能把设备挂到根")
	expectUnsupported(t, rt, "sysconfig.disk.mount", `{"device":"/dev/sdb1","mount_point":"/mnt/data"}`)
}

// TestDiskUmountValidation 校验关键挂载点保护。
func TestDiskUmountValidation(t *testing.T) {
	rt := newTestRuntime(t, nil)
	// {} 属零参数：按 G-33 A1 先判通道（不可用+原因），不抛参数错误。
	expectUnsupported(t, rt, "sysconfig.disk.umount", `{}`)
	expectInvalid(t, rt, "sysconfig.disk.umount", `{"mount_point":"/"}`, "不能卸载关键挂载点")
	expectInvalid(t, rt, "sysconfig.disk.umount", `{"mount_point":"/usr"}`, "不能卸载关键挂载点")
	expectInvalid(t, rt, "sysconfig.disk.umount", `{"mount_point":"/etc"}`, "不能卸载关键挂载点")
	expectUnsupported(t, rt, "sysconfig.disk.umount", `{"mount_point":"/mnt/data"}`)
}

// TestWriteMethodsNeverSucceed 是**红线断言**：任何写方法在任何合法参数下都不得成功。
//
// 用一张「最可能合法」的参数表遍历全部写方法；只要有一个返回 nil error，
// 就说明有人加了伪成功的执行路径。
func TestWriteMethodsNeverSucceed(t *testing.T) {
	rt := newTestRuntime(t, nil)
	payloads := map[string]string{
		"sysconfig.hostname.set":   `{"hostname":"kore-host"}`,
		"sysconfig.timezone.set":   `{"timezone":"UTC"}`,
		"sysconfig.swap.set":       `{"action":"create","size_mb":1024}`,
		"sysconfig.hosts.set":      `{"entries":[{"ip":"10.0.0.5","hostnames":["db"]}]}`,
		"sysconfig.sysctl.set":     `{"key":"vm.swappiness","value":"10"}`,
		"sysconfig.sysctl.persist": `{"items":[{"key":"vm.swappiness","value":"10"}]}`,
		"sysconfig.disk.mount":     `{"device":"/dev/sdb1","mount_point":"/mnt/data"}`,
		"sysconfig.disk.umount":    `{"mount_point":"/mnt/data"}`,
	}
	for _, method := range writeMethods {
		payload, ok := payloads[method]
		if !ok {
			t.Fatalf("写方法 %s 缺少测试载荷（新增方法必须在此登记）", method)
		}
		result, perr := rt.Call(method, []byte(payload))
		if perr == nil {
			t.Fatalf("%s 返回成功（result=%s），违反「不得伪成功」红线", method, string(result))
		}
		if perr.Code != pluginapi.E_UNSUPPORTED && perr.Code != pluginapi.E_NEED_ROOT {
			t.Fatalf("%s 期望 E_UNSUPPORTED/E_NEED_ROOT，实际 %s: %s", method, perr.Code, perr.Message)
		}
	}
}
