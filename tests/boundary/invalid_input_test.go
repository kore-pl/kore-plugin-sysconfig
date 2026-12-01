package boundary

import (
	"strings"
	"testing"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// TestEmptyAndMalformedParams 校验畸形 params 不被 panic、不被误解。
func TestEmptyAndMalformedParams(t *testing.T) {
	rt := newRuntime(t, map[string]string{"proc/uptime": "1 1\n"})
	// 非对象 JSON：所有写方法必须回 E_INVALID。
	for _, payload := range []string{`[]`, `"string"`, `123`, `true`, `[1,2,3]`} {
		for _, method := range []string{
			"sysconfig.hostname.set", "sysconfig.timezone.set", "sysconfig.swap.set",
			"sysconfig.hosts.set", "sysconfig.sysctl.set", "sysconfig.sysctl.persist",
			"sysconfig.disk.mount", "sysconfig.disk.umount",
		} {
			if _, code := call(rt, method, payload); code != pluginapi.E_INVALID {
				t.Fatalf("%s(%s) 期望 E_INVALID，实际 %q", method, payload, code)
			}
		}
	}
}

// TestHugePayloadRejected 校验超大输入被拒（不 OOM、不静默截断）。
func TestHugePayloadRejected(t *testing.T) {
	rt := newRuntime(t, map[string]string{"proc/uptime": "1 1\n"})
	// 513 条 hosts 条目超过 512 上限。
	var builder strings.Builder
	builder.WriteString(`{"entries":[`)
	for i := 0; i < 513; i++ {
		if i > 0 {
			builder.WriteString(",")
		}
		builder.WriteString(`{"ip":"10.0.0.1","hostnames":["h"]}`)
	}
	builder.WriteString(`]}`)
	if _, code := call(rt, "sysconfig.hosts.set", builder.String()); code != pluginapi.E_INVALID {
		t.Fatalf("超限条目应回 E_INVALID，实际 %q", code)
	}

	// 65 个 sysctl 项超过 64 上限。
	builder.Reset()
	builder.WriteString(`{"items":[`)
	for i := 0; i < 65; i++ {
		if i > 0 {
			builder.WriteString(",")
		}
		builder.WriteString(`{"key":"vm.swappiness","value":"10"}`)
	}
	builder.WriteString(`]}`)
	if _, code := call(rt, "sysconfig.sysctl.persist", builder.String()); code != pluginapi.E_INVALID {
		t.Fatalf("超限 items 应回 E_INVALID，实际 %q", code)
	}
}

// TestInjectionAttemptsRejected 是注入面断言：路径 / 命令 / 参数三类逃逸全部被拒。
func TestInjectionAttemptsRejected(t *testing.T) {
	rt := newRuntime(t, map[string]string{"proc/uptime": "1 1\n"})
	attempts := []struct{ method, payload, fragment string }{
		// 命令注入（argv 不经 shell，但仍要在参数层拒绝怪字符）
		{"sysconfig.hostname.set", `{"hostname":"a; rm -rf /"}`, "只能包含字母"},
		{"sysconfig.hostname.set", `{"hostname":"$(id)"}`, "只能包含字母"},
		{"sysconfig.hostname.set", `{"hostname":"a` + "`id`" + `"}`, "只能包含字母"},
		// 路径穿越
		{"sysconfig.swap.set", `{"action":"create","size_mb":1024,"path":"../../etc/shadow"}`, "不能包含 .."},
		{"sysconfig.disk.mount", `{"device":"/dev/../../etc/passwd","mount_point":"/mnt"}`, "不能包含 .."},
		{"sysconfig.disk.umount", `{"mount_point":"/mnt/../../etc"}`, "不能包含 .."},
		// 危险 sysctl
		{"sysconfig.sysctl.set", `{"key":"kernel.core_pattern","value":"|/tmp/pwn"}`, "不在可写白名单"},
		{"sysconfig.sysctl.set", `{"key":"kernel.modprobe","value":"/tmp/pwn"}`, "不在可写白名单"},
		// 时区穿越
		{"sysconfig.timezone.set", `{"timezone":"../../../etc/passwd"}`, "不在允许列表"},
	}
	for _, attempt := range attempts {
		_, code := call(rt, attempt.method, attempt.payload)
		if code != pluginapi.E_INVALID {
			t.Fatalf("%s(%s) 期望 E_INVALID，实际 %q", attempt.method, attempt.payload, code)
		}
	}
}

// TestControlCharactersRejected 校验控制字符（NUL / 换行 / tab）在关键字段被拒。
func TestControlCharactersRejected(t *testing.T) {
	rt := newRuntime(t, map[string]string{"proc/uptime": "1 1\n"})
	cases := []struct{ method, payload string }{
		{"sysconfig.hostname.set", `{"hostname":"bad\nname"}`},
		{"sysconfig.hostname.set", `{"hostname":"bad\tname"}`},
		{"sysconfig.disk.umount", `{"mount_point":"/mnt\ndata"}`},
	}
	for _, tc := range cases {
		if _, code := call(rt, tc.method, tc.payload); code != pluginapi.E_INVALID {
			t.Fatalf("%s(%s) 期望 E_INVALID，实际 %q", tc.method, tc.payload, code)
		}
	}
}
