package main

import (
	"testing"

	"github.com/pengtang1024/kore-plugin-sysconfig/internal/sysconfig"
	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// TestWriteMethodsZeroParamZeroInvalid 是 G-33 A1 判据的 in-process 零参数用例：
// 写方法在**参数缺失**时不得返回 E_INVALID（那是"参数错"），而应回落到
// 「能力不可用」类错误（本插件为 E_UNSUPPORTED）或给出"缺什么字段"的引导。
//
// 为什么这条判据存在：小白用户点开页面随手点按钮时，最先撞到的就是"没填参数"。
// 如果此时提示"参数不合法"，用户不知道要填什么、也不知道这个功能根本用不了。
// 正确行为是：先告诉他"这个功能当前不可用 + 为什么"（可行动的下一步），
// 而不是抛一个参数错误让他去猜。
//
// 实现走 dispatch()（package main 的 in-process 入口，不碰真系统）。
func TestWriteMethodsZeroParamZeroInvalid(t *testing.T) {
	cfg := config{id: "sysconfig", version: "0.1.0"}
	rt := newMainTestRuntime(t)

	writeVerbs := []string{
		"hostname.set", "timezone.set", "swap.set", "hosts.set",
		"sysctl.set", "sysctl.persist", "disk.mount", "disk.umount",
	}
	for _, verb := range writeVerbs {
		request := &pluginapi.Request{Method: "sysconfig." + verb, ID: "req", ReqID: "r"}
		response, _ := dispatch(request, cfg, rt, testLogger())
		if response.Error == nil {
			t.Fatalf("%s 零参数不得返回成功", verb)
		}
		if response.Error.Code == pluginapi.E_INVALID {
			t.Fatalf("%s 零参数返回了 E_INVALID（应回落到 E_UNSUPPORTED 等能力类错误，"+
				"让用户看到「功能不可用 + 原因」而不是「参数错」）", verb)
		}
		if response.Error.Message == "" {
			t.Fatalf("%s 零参数必须给出可读说明", verb)
		}
	}
}

// TestReadMethodsZeroParamSucceed 是同一判据的读侧：只读方法零参数必须成功。
func TestReadMethodsZeroParamSucceed(t *testing.T) {
	cfg := config{id: "sysconfig", version: "0.1.0"}
	rt := newMainTestRuntime(t)
	readVerbs := []string{
		"overview", "hostname.get", "timezone.get", "swap.get",
		"hosts.get", "sysctl.get", "disk.list", "capabilities",
	}
	for _, verb := range readVerbs {
		request := &pluginapi.Request{Method: "sysconfig." + verb, ID: "req", ReqID: "r"}
		response, _ := dispatch(request, cfg, rt, testLogger())
		if response.Error != nil {
			t.Fatalf("%s 零参数应成功，实际 %s: %s", verb, response.Error.Code, response.Error.Message)
		}
	}
}

// TestWriteMethodsZeroParamRootIndependent 强制以 root 身份跑同一组零参数请求，
// 证明 G-33 A1 的答复与 uid 无关：即便 root 下通道闸门放行，也不许落到 E_INVALID。
// 这条测试让非 root 的 CI 也能守住 root 场景，不必每次都走提权通道。
func TestWriteMethodsZeroParamRootIndependent(t *testing.T) {
	cfg := config{id: "sysconfig", version: "0.1.0"}
	tmp := t.TempDir()
	isRoot := true
	rt := sysconfig.NewRuntime(sysconfig.Options{
		Root:     tmp + "/",
		StateDir: tmp + "/data",
		PluginID: "sysconfig",
		Version:  "0.1.0",
		RootUser: &isRoot,
	})
	writeVerbs := []string{
		"hostname.set", "timezone.set", "swap.set", "hosts.set",
		"sysctl.set", "sysctl.persist", "disk.mount", "disk.umount",
	}
	for _, verb := range writeVerbs {
		request := &pluginapi.Request{Method: "sysconfig." + verb, ID: "req", ReqID: "r"}
		response, _ := dispatch(request, cfg, rt, testLogger())
		if response.Error == nil {
			t.Fatalf("%s(root) 零参数不得返回成功", verb)
		}
		if response.Error.Code == pluginapi.E_INVALID {
			t.Fatalf("%s(root) 零参数返回了 E_INVALID（必须 UID 无关地回能力类错误）", verb)
		}
		if response.Error.Message == "" {
			t.Fatalf("%s(root) 零参数必须给出可读说明", verb)
		}
	}
}
