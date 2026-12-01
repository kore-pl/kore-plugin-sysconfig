package sysconfig

import (
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// TestShapeBlockersNonEmpty 断言当前宿主协议层确实缺通道。
//
// 这不是"为了让测试绿而写的断言"：它把**实测结论**固定下来。一旦内核补齐
// hostnamectl / timedatectl / sysctl / mount / umount / swapon 形状或对应
// file_write 类别，本测试会**失败**，提醒开发者「闸门该放行了、该去声明
// root_actions 并 bump requires_kore」——这是有意设计的行为变更信号，
// 不是脆弱的断言。
func TestShapeBlockersNonEmpty(t *testing.T) {
	blockers := ShapeBlockers()
	if len(blockers) == 0 {
		t.Fatal("宿主协议层已提供全部通道，本插件必须改为实现写执行路径并声明 root_actions；请更新 gate.go 与本测试")
	}
	// 每条 blocker 必须有结构化字段，不能是空壳。
	for _, blocker := range blockers {
		if blocker.Need == "" || blocker.Why == "" || blocker.NextStep == "" {
			t.Fatalf("blocker 字段不完整：%+v", blocker)
		}
		if blocker.Kind != "root_action_shape" && blocker.Kind != "file_write_class" {
			t.Fatalf("未知 blocker.Kind=%q", blocker.Kind)
		}
	}
}

// TestAllWriteMethodsBlocked 断言全部写方法当前都被闸门拦下（fail-closed）。
func TestAllWriteMethodsBlocked(t *testing.T) {
	for _, method := range writeMethods {
		ok, reason := Writable(method)
		if ok {
			t.Fatalf("%s 不应被放行（宿主无对应受控通道）", method)
		}
		if reason == "" {
			t.Fatalf("%s 被拦下但没给原因", method)
		}
	}
}

// TestReadMethodsNeverBlocked 断言只读方法永远不依赖写通道。
func TestReadMethodsNeverBlocked(t *testing.T) {
	// 只读方法不进 writeRequirements；这里断言它们不在写清单里。
	for _, readMethod := range readMethods {
		for _, writeMethod := range writeMethods {
			if readMethod == writeMethod {
				t.Fatalf("%s 同时出现在只读与写清单里", readMethod)
			}
		}
	}
}

// TestWritableUnknownMethodFailsClosed 断言未登记方法不被默认放行。
func TestWritableUnknownMethodFailsClosed(t *testing.T) {
	ok, reason := Writable("sysconfig.not.a.method")
	if ok || reason == "" {
		t.Fatalf("未知方法必须 fail-closed，ok=%v reason=%q", ok, reason)
	}
}

// TestWriteRequirementTableCoversWriteMethods 断言两个清单一一对应。
//
// 缺一条就意味着某个写方法绕过了闸门（它能被调用却查不到通道要求）。
func TestWriteRequirementTableCoversWriteMethods(t *testing.T) {
	covered := make(map[string]struct{}, len(writeRequirements))
	for _, req := range writeRequirements {
		covered[req.Method] = struct{}{}
	}
	for _, method := range writeMethods {
		if _, ok := covered[method]; !ok {
			t.Fatalf("写方法 %s 没有在 writeRequirements 中登记通道要求（会绕过闸门）", method)
		}
	}
}

// TestCapabilitiesReportShape 校验 capabilities 输出的结构完整性。
func TestCapabilitiesReportShape(t *testing.T) {
	report := capabilitiesReport("sysconfig", "0.1.0", false)
	if report.PluginID != "sysconfig" || report.Version != "0.1.0" {
		t.Fatalf("自我标识错误：%+v", report)
	}
	if len(report.Methods) != len(readMethods)+len(writeMethods) {
		t.Fatalf("方法数=%d，期望 %d", len(report.Methods), len(readMethods)+len(writeMethods))
	}
	for _, method := range report.Methods {
		switch method.Effect {
		case "read":
			if !method.Available {
				t.Fatalf("只读方法 %s 不应不可用", method.Method)
			}
		case "write":
			if method.Available {
				t.Fatalf("写方法 %s 当前应不可用", method.Method)
			}
			if method.Reason == "" {
				t.Fatalf("不可用的写方法 %s 必须给原因", method.Method)
			}
		default:
			t.Fatalf("未知 effect=%q", method.Effect)
		}
	}
	if len(report.Blockers) == 0 {
		t.Fatal("blockers 不应为空")
	}
}

// TestInfoJSONHonestDeclaration 校验 info.json 的诚实性：没有写通道就不许声明 root_actions。
//
// 这是 G-20 / ADR-0018 的核心断言：声明了却执行不了，比不声明更糟。
func TestInfoJSONHonestDeclaration(t *testing.T) {
	data, err := os.ReadFile("../../info.json")
	if err != nil {
		t.Fatalf("读取 info.json: %v", err)
	}
	var info struct {
		ID           string                 `json:"id"`
		DepthLevel   string                 `json:"depth_level"`
		RequiresRoot bool                   `json:"requires_root"`
		RootActions  []pluginapi.RootAction `json:"root_actions"`
	}
	if err := json.Unmarshal(data, &info); err != nil {
		t.Fatalf("解析 info.json: %v", err)
	}
	if info.ID != "sysconfig" {
		t.Fatalf("id=%q", info.ID)
	}
	// 当前写通道全缺 → 必须如实声明 basic + 无 root_actions。
	if len(info.RootActions) != 0 {
		t.Fatalf("宿主无受控通道时不得声明 root_actions（当前 %d 条）", len(info.RootActions))
	}
	if info.RequiresRoot {
		t.Fatal("没有 root_actions 时不应声明 requires_root=true（会误导用户以为已获提权）")
	}
	if info.DepthLevel != "basic" {
		t.Fatalf("写面未实现时深度等级必须如实声明 basic，实际 %q", info.DepthLevel)
	}
}

// TestInfoJSONRootActionsPassSDK 断言（未来的）root_actions 逐条过 SDK 校验。
//
// 现在清单为空，测试仍是有效的前置门禁：一旦有人加动作而形状不合法，
// 这里立刻红，而不是等内核安装时才发现。
func TestInfoJSONRootActionsPassSDK(t *testing.T) {
	data, err := os.ReadFile("../../info.json")
	if err != nil {
		t.Fatalf("读取 info.json: %v", err)
	}
	var info struct {
		RootActions []pluginapi.RootAction `json:"root_actions"`
	}
	if err := json.Unmarshal(data, &info); err != nil {
		t.Fatalf("解析 info.json: %v", err)
	}
	for _, action := range info.RootActions {
		if err := pluginapi.ValidateRootAction(action); err != nil {
			t.Fatalf("root_action %s 未通过 SDK 校验: %v", action.ID, err)
		}
	}
}

// TestMethodCapabilitiesCoverBusinessVerbs 断言 info.json 的 method_capabilities
// 覆盖全部业务方法，且值只允许 system:read / system:admin。
func TestMethodCapabilitiesCoverBusinessVerbs(t *testing.T) {
	data, err := os.ReadFile("../../info.json")
	if err != nil {
		t.Fatalf("读取 info.json: %v", err)
	}
	var info struct {
		MethodCapabilities map[string]string `json:"method_capabilities"`
	}
	if err := json.Unmarshal(data, &info); err != nil {
		t.Fatalf("解析 info.json: %v", err)
	}
	for _, method := range append(append([]string{}, readMethods...), writeMethods...) {
		capability, ok := info.MethodCapabilities[method]
		if !ok {
			t.Fatalf("info.json 缺少方法 %s 的能力声明", method)
		}
		if capability != "system:read" && capability != "system:admin" {
			t.Fatalf("%s 的能力 %q 不在允许枚举内", method, capability)
		}
	}
	// 写方法必须是 system:admin，只读方法必须是 system:read。
	for _, method := range writeMethods {
		if info.MethodCapabilities[method] != "system:admin" {
			t.Fatalf("写方法 %s 的能力应为 system:admin", method)
		}
	}
	for _, method := range readMethods {
		if info.MethodCapabilities[method] != "system:read" {
			t.Fatalf("只读方法 %s 的能力应为 system:read", method)
		}
	}
}

// TestBlockerTextIsActionable 断言阻塞说明里带可执行下一步（不是空话）。
func TestBlockerTextIsActionable(t *testing.T) {
	for _, blocker := range ShapeBlockers() {
		if !strings.Contains(blocker.NextStep, "pkg/pluginapi") {
			t.Fatalf("blocker.NextStep 必须指向具体代码位置：%q", blocker.NextStep)
		}
		if !strings.Contains(blocker.NextStep, "ADR") {
			t.Fatalf("blocker.NextStep 必须说明需要 ADR：%q", blocker.NextStep)
		}
	}
}
