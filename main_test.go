package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// TestNormalizeMethod 校验全名与裸名都归一到 sysconfig.<verb>。
func TestNormalizeMethod(t *testing.T) {
	cases := map[string]string{
		"sysconfig.overview":   "sysconfig.overview",
		"overview":             "sysconfig.overview",
		"hostname.get":         "sysconfig.hostname.get",
		"sysconfig.disk.mount": "sysconfig.disk.mount",
		"sysctl.persist":       "sysconfig.sysctl.persist",
	}
	for input, want := range cases {
		got, ok := normalizeMethod(input, "sysconfig")
		if !ok || got != want {
			t.Fatalf("normalizeMethod(%q)=%q,%v，期望 %q", input, got, ok, want)
		}
	}
	for _, bad := range []string{"", "kore.ping", "sysconfig.unknown", "other.overview"} {
		if _, ok := normalizeMethod(bad, "sysconfig"); ok {
			t.Fatalf("%q 不应被识别为业务方法", bad)
		}
	}
}

// TestBusinessVerbsMatchInfoJSON 断言方法清单与 info.json 的方法能力表一一对应。
//
// 两侧漂移会让内核按 method_capabilities 校验时与插件实际分发不一致：
// 要么方法调不到，要么能力判定用错值。
func TestBusinessVerbsMatchInfoJSON(t *testing.T) {
	data, err := readInfoJSON()
	if err != nil {
		t.Fatalf("%v", err)
	}
	var info struct {
		MethodCapabilities map[string]string `json:"method_capabilities"`
	}
	if err := json.Unmarshal(data, &info); err != nil {
		t.Fatalf("解析 info.json: %v", err)
	}
	declared := make(map[string]struct{}, len(info.MethodCapabilities))
	for method := range info.MethodCapabilities {
		declared[method] = struct{}{}
	}
	for _, verb := range businessVerbs {
		full := "sysconfig." + verb
		if _, ok := declared[full]; !ok {
			t.Fatalf("info.json 缺少方法 %s（businessVerbs 有、method_capabilities 无）", full)
		}
		delete(declared, full)
	}
	for leftover := range declared {
		t.Fatalf("info.json 声明了 %s，但 businessVerbs 里没有（会 404）", leftover)
	}
}

// TestDispatchKorePing 校验协议内置方法。
func TestDispatchKorePing(t *testing.T) {
	cfg := config{id: "sysconfig", version: "0.1.0"}
	rt := newMainTestRuntime(t)
	response, shutdown := dispatch(&pluginapi.Request{
		Method: "kore.ping", ID: "req-1", ReqID: "r-1",
	}, cfg, rt, testLogger())
	if shutdown {
		t.Fatal("kore.ping 不应触发关机")
	}
	if response.Error != nil {
		t.Fatalf("kore.ping 失败: %v", response.Error)
	}
	var status statusResult
	if err := json.Unmarshal(response.Result, &status); err != nil {
		t.Fatalf("解析 ping 结果: %v", err)
	}
	if status.Status != "ready" {
		t.Fatalf("status=%q", status.Status)
	}
}

// TestDispatchShutdown 校验 kore.shutdown 触发优雅退出。
func TestDispatchShutdown(t *testing.T) {
	cfg := config{id: "sysconfig"}
	response, shutdown := dispatch(&pluginapi.Request{Method: "kore.shutdown"}, cfg, newMainTestRuntime(t), testLogger())
	if !shutdown {
		t.Fatal("kore.shutdown 应触发退出")
	}
	if response.Error != nil {
		t.Fatalf("shutdown 不应报错: %v", response.Error)
	}
}

// TestDispatchUnknownMethod 校验未知方法回 E_NOTFOUND。
func TestDispatchUnknownMethod(t *testing.T) {
	cfg := config{id: "sysconfig"}
	response, _ := dispatch(&pluginapi.Request{Method: "sysconfig.nope"}, cfg, newMainTestRuntime(t), testLogger())
	if response.Error == nil || response.Error.Code != pluginapi.E_NOTFOUND {
		t.Fatalf("期望 E_NOTFOUND，实际 %+v", response.Error)
	}
}

// TestDispatchRejectsIDMismatch 校验请求里的其它插件 id 不会被归一。
func TestDispatchRejectsIDMismatch(t *testing.T) {
	cfg := config{id: "sysconfig"}
	response, _ := dispatch(&pluginapi.Request{Method: "other.overview"}, cfg, newMainTestRuntime(t), testLogger())
	if response.Error == nil || response.Error.Code != pluginapi.E_NOTFOUND {
		t.Fatalf("其它插件的方法必须 404，实际 %+v", response.Error)
	}
}

// TestLoadConfigRequiresSocket 校验缺 KORE_PLUGIN_SOCK 时启动失败（不静默用默认值）。
func TestLoadConfigRequiresSocket(t *testing.T) {
	t.Setenv("KORE_PLUGIN_SOCK", "")
	if _, err := loadConfig(); err == nil {
		t.Fatal("缺 socket 环境变量必须启动失败")
	}
	// 协议主版本在编译期已由 embed 固定，这里只校验失败路径的消息可读。
	_, err := loadConfig()
	if err != nil && !strings.Contains(err.Error(), "KORE_PLUGIN_SOCK") {
		t.Fatalf("错误消息应指明缺失的环境变量：%v", err)
	}
}
