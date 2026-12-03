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
		switch blocker.Kind {
		case "root_action_shape", "root_action_tail", "file_write_class", "file_write_model":
		default:
			t.Fatalf("未知 blocker.Kind=%q", blocker.Kind)
		}
	}
}

// TestWriteMethodsGateByLayer 断言闸门按层判定：已接线的动态值方法在协议层放行，
// 未接线的文件写入仍被拦下且给原因。
func TestWriteMethodsGateByLayer(t *testing.T) {
	rt := NewRuntime(Options{Root: "/", RootUser: boolPtr(false)})
	for _, method := range writeMethods {
		ok, reason := Writable(method)
		if !ok && reason == "" {
			t.Fatalf("%s 被拦下但没给原因", method)
		}
		if writeImplemented[method] && !ok {
			t.Fatalf("%s 已接线且协议层有形状，协议层不应拦", method)
		}
		// 未接线的方法即使协议层有类别，运行期闸门也必须拦住。
		if !writeImplemented[method] {
			if perr := rt.writeBlocked(method); perr == nil {
				t.Fatalf("%s 未接线，运行期闸门必须拦住", method)
			}
		}
	}
}

// boolPtr 返回指向 v 的指针（测试用）。
func boolPtr(v bool) *bool { return &v }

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
	report := capabilitiesReport("sysconfig", "0.1.0", false, true)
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
			want := writeImplemented[method.Method]
			if method.Available != want {
				t.Fatalf("写方法 %s available=%v，期望 %v（以 writeImplemented 为准）",
					method.Method, method.Available, want)
			}
			if !method.Available && method.Reason == "" {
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
	// 7 条 root_actions 必须精确对应已接线的 7 个受控命令（不多不少）。
	want := map[string]bool{
		"hostnamectl": true, "timedatectl": true, "sysctl": true,
		"swapon": true, "swapoff": true, "mount": true, "umount": true,
	}
	if len(info.RootActions) != len(want) {
		t.Fatalf("root_actions=%d 条，期望 %d 条", len(info.RootActions), len(want))
	}
	for _, action := range info.RootActions {
		if len(action.Argv) == 0 {
			t.Fatalf("root_action %s 没有 argv", action.ID)
		}
		if !want[action.Argv[0]] {
			t.Fatalf("root_action %s 的命令 %q 不在已接线命令集里", action.ID, action.Argv[0])
		}
		delete(want, action.Argv[0])
	}
	if len(want) != 0 {
		t.Fatalf("以下命令缺少 root_action 声明：%v", want)
	}
	if info.RequiresRoot {
		t.Fatal("插件自身不以 root 运行，不应声明 requires_root=true")
	}
	if info.DepthLevel != "production" {
		t.Fatalf("写面已接线时深度等级应为 production，实际 %q", info.DepthLevel)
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
		// 下一步必须能落到「哪份 ADR / 哪个内核文件」，不是空话。
		if !strings.Contains(blocker.NextStep, "ADR-") {
			t.Fatalf("blocker.NextStep 必须指向具体 ADR：%q", blocker.NextStep)
		}
		if !strings.Contains(blocker.NextStep, "pluginapi") &&
			!strings.Contains(blocker.NextStep, "filewrite") {
			t.Fatalf("blocker.NextStep 必须指向具体代码位置（pluginapi / filewrite）：%q", blocker.NextStep)
		}
	}
}

// ---- ADR-0073 类名口径与 Tail 缺口判据（0.1.1）----
//
// 本组断言把「类名对齐」与「Tail 是真实阻塞」两件事锁成可执行判据：
// 一旦内核补了 Tail 或发布了含 sysctl.conf.d 的 SDK，这里会红，提醒去实现执行路径。

// TestFileClassNamesAlignedWithKernel 断言本插件只引用内核**真实存在**的类别名。
//
// `hosts.file` / `swap.fstab.d` 是 0.1.0 虚构的类名（内核从未收录），
// ADR-0073 §3.4 明确因「Dir 只能填 /etc/ → 等于放开任意 /etc/*.conf」而否决。
// 本测试确保它们不会回来。
func TestFileClassNamesAlignedWithKernel(t *testing.T) {
	allowed := map[string]struct{}{"sysctl.conf.d": {}}
	for _, req := range writeRequirements {
		if req.FileClass == "" {
			continue
		}
		if _, ok := allowed[req.FileClass]; !ok {
			t.Fatalf("%s 引用了非内核类别名 %q（禁止虚构类名，ADR-0073 §3.4）",
				req.Method, req.FileClass)
		}
	}
	// 反向：仓库内不得再出现两个被否决的虚构类名。
	for _, banned := range []string{"hosts.file", "swap.fstab.d"} {
		for _, req := range writeRequirements {
			if req.FileClass == banned {
				t.Fatalf("类名 %q 已被 ADR-0073 §3.4 否决，不得再出现在 gate 表中", banned)
			}
		}
	}
}

// TestUnlandedFileTargetsHaveNoFakeClass 断言 hosts / fstab 走「待扩模型」而非虚构类别。
func TestUnlandedFileTargetsHaveNoFakeClass(t *testing.T) {
	for _, method := range []string{"sysconfig.hosts.set"} {
		found := false
		for _, req := range writeRequirements {
			if req.Method != method {
				continue
			}
			found = true
			if req.FileClass != "" {
				t.Fatalf("%s 不得声明 file_write 类别（内核无对应文件模型），实际 %q",
					method, req.FileClass)
			}
			if !strings.Contains(req.NextStep, "filewrite") {
				t.Fatalf("%s 的下一步必须指向内核 filewrite 文件模型，实际 %q", method, req.NextStep)
			}
		}
		if !found {
			t.Fatalf("%s 未登记写通道要求", method)
		}
	}
}

// TestDynamicValueMethodsUnblockedByTail 断言「需要用户传值」的方法已具备受控 Tail，
// 并且本插件确实接线了执行路径（否则只能继续如实拒绝）。
func TestDynamicValueMethodsUnblockedByTail(t *testing.T) {
	rt := NewRuntime(Options{Root: "/", RootAction: func(string, []string) ([]byte, int, error) {
		return nil, 0, nil
	}})
	for _, method := range []string{
		"sysconfig.hostname.set",
		"sysconfig.timezone.set",
		"sysconfig.swap.set",
		"sysconfig.disk.mount",
		"sysconfig.disk.umount",
	} {
		var command string
		for _, req := range writeRequirements {
			if req.Method == method {
				command = req.Command
			}
		}
		if command == "" {
			t.Fatalf("%s 未登记命令名", method)
		}
		policy, ok := pluginapi.RootCommandPolicies[command]
		if !ok {
			t.Fatalf("SDK 缺少命令 %s 的策略", command)
		}
		if !commandHasTail(policy) {
			t.Fatalf("%s 的 %s 仍无受控 Tail，用户值无法安全传入", method, command)
		}
		if ok, _ := Writable(method); !ok {
			t.Fatalf("%s 协议层应已放行", method)
		}
		if !writeImplemented[method] {
			t.Fatalf("%s 未接线执行路径", method)
		}
		if perr := rt.writeBlocked(method); perr != nil {
			t.Fatalf("%s 在通道可用时应放行，实际 %v", method, perr)
		}
	}
}

// commandHasTail 报告一条命令策略是否至少有一条形状允许追加参数。
func commandHasTail(policy pluginapi.CommandPolicy) bool {
	for _, pattern := range policy.Patterns {
		if len(pattern.Tail) > 0 {
			return true
		}
	}
	return false
}

// TestUnimplementedWritesStillBlocked 断言未接线的文件写入继续如实拒绝，
// 不能因为 SDK 有了 sysctl.conf.d 类别就宣称可用。
func TestUnimplementedWritesStillBlocked(t *testing.T) {
	rt := NewRuntime(Options{Root: "/", RootAction: func(string, []string) ([]byte, int, error) {
		return nil, 0, nil
	}})
	for _, method := range []string{"sysconfig.hosts.set", "sysconfig.sysctl.persist"} {
		perr := rt.writeBlocked(method)
		if perr == nil {
			t.Fatalf("%s 尚未接线，必须继续拒绝", method)
		}
		if perr.Code != pluginapi.E_UNSUPPORTED {
			t.Fatalf("%s 错误码=%q 期望 E_UNSUPPORTED", method, perr.Code)
		}
		if !strings.Contains(perr.Message, "受控") {
			t.Fatalf("%s 原因未说明文件写缺口：%q", method, perr.Message)
		}
	}
}

// TestBlockerKindClassification 锁定四类缺口的归类，避免「真实类别缺口」被
// 笼统说成「要扩文件模型」（会误导维护者去改错的层）。
func TestBlockerKindClassification(t *testing.T) {
	byNeed := map[string]string{}
	for _, blocker := range ShapeBlockers() {
		byNeed[blocker.Need] = blocker.Kind
	}
	// sysctl 系列：内核已落地的真实类别名，缺的是 SDK 尚未收录 → file_write_class。
	for need, kind := range byNeed {
		if strings.Contains(need, "sysctl.conf.d") && kind != "file_write_class" {
			t.Fatalf("%q 应归类为 file_write_class，实际 %q", need, kind)
		}
	}
	// hosts/fstab：连文件模型都没有（固定单文件），且不得虚构类名 → file_write_model。
	for need, kind := range byNeed {
		if strings.Contains(need, "filewrite") && kind != "file_write_model" {
			t.Fatalf("%q 应归类为 file_write_model，实际 %q", need, kind)
		}
	}
	// 需用户传值的命令：形状缺失或 Tail 缺失，都属于 root_action_*。
	for need, kind := range byNeed {
		for _, cmd := range []string{"hostnamectl", "timedatectl", "swapon", "mount", "umount"} {
			if strings.Contains(need, cmd) {
				if kind != "root_action_shape" && kind != "root_action_tail" {
					t.Fatalf("%q 应归类为 root_action_*，实际 %q", need, kind)
				}
			}
		}
	}
}
