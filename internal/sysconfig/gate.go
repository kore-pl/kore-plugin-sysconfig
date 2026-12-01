package sysconfig

import (
	"fmt"
	"os"
	"strings"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// 本文件是**写能力的诚实闸门**（ADR-0023 / ADR-0018 / ADR-0022 的合规落点）。
//
// 为什么不直接写：
//
//	ADR-0018 规定插件进程永不获得 root，需要 root 的动作只能声明成 info.json 的
//	root_actions，由内核按**受控命令形状**代理执行（ADR-0022 的 RootCommandPolicies）。
//	形状表是内核协议层（pkg/pluginapi/rootpolicy.go）的白名单，插件无法扩充。
//
// 本插件需要而宿主协议层**尚未提供**的通道（结论来自 ValidateRootAction 实测，非猜测）：
//
//	hostnamectl set-hostname <name>   → 需 hostnamectl 形状
//	timedatectl set-timezone <tz>     → 需 timedatectl 形状
//	sysctl -w <key>=<value>           → 需 sysctl 形状
//	mount / umount <dev> <dir>        → 需 mount / umount 形状
//	swapon / swapoff <file>           → 需 swapon / swapoff 形状
//	写 /etc/hosts、/etc/sysctl.d/、/etc/fstab → 需对应 file_write 类别
//
// 因此插件**不声明**这些 root_actions（声明了就过不了内核 schema 校验、装不上），
// 写方法一律返回 E_UNSUPPORTED + 可读下一步，**绝不伪成功**。
//
// 闸门是**运行时自检**而非硬编码布尔：一旦内核补齐形状/类别，把它声明进 info.json
// 并按 requires_kore 收窄后，本闸门自动放行，无需改这里的分支逻辑。自检直接调用
// SDK 的 ValidateRootAction / FileWritePrefixClasses，所以结论与内核安装期校验同源。

// shapeRequirement 是一条写通道对宿主协议层的要求。
type shapeRequirement struct {
	// Method 是依赖它的方法（完整方法名）。
	Method string
	// Command 是命令名；空表示该通道只需要 file_write 类别。
	Command string
	// SampleArgv 是一条能表达该动作的最小 argv（形状探测用）。
	SampleArgv []string
	// FileClass 非空时表示还依赖一个 file_write 类别。
	FileClass string
	// FileDir 是 file_write 类别要求的目录（target 必须逐字等于它）。
	FileDir string
	// Why 是缺它就不能写的原因。
	Why string
}

// writeRequirements 是本插件全部写通道对宿主的要求清单（顺序即 UI 展示顺序）。
var writeRequirements = []shapeRequirement{
	{
		Method:     "sysconfig.hostname.set",
		Command:    "hostnamectl",
		SampleArgv: []string{"hostnamectl", "set-hostname", "kore-host"},
		Why:        "改主机名需要以 root 执行 hostnamectl set-hostname，插件进程无 root（ADR-0018）",
	},
	{
		Method:     "sysconfig.timezone.set",
		Command:    "timedatectl",
		SampleArgv: []string{"timedatectl", "set-timezone", "UTC"},
		Why:        "改时区需要以 root 执行 timedatectl set-timezone，插件进程无 root（ADR-0018）",
	},
	{
		Method:    "sysconfig.hosts.set",
		FileClass: "hosts.file",
		FileDir:   "/etc/hosts/",
		Why:       "写 /etc/hosts 需要 file_write 受控类别（写前备份 + 原子写 + 账本回滚，ADR-0028/ADR-0023）",
	},
	{
		Method:    "sysconfig.sysctl.set",
		FileClass: "sysctl.conf.d",
		FileDir:   "/etc/sysctl.d/",
		Why:       "持久化内核参数需要 file_write 受控类别写到 /etc/sysctl.d/（ADR-0028 曾规划该目录，协议类别表尚未收录）",
	},
	{
		Method:     "sysconfig.swap.set",
		Command:    "swapon",
		SampleArgv: []string{"swapon", "/var/lib/kore/data/swapfile"},
		FileClass:  "swap.fstab.d",
		FileDir:    "/etc/sysctl.d/",
		Why:        "启停 swap 需要 root 执行 swapon/swapoff，fstab 追加需要受控写类别",
	},
	{
		Method:     "sysconfig.disk.mount",
		Command:    "mount",
		SampleArgv: []string{"mount", "/dev/sdb1", "/mnt"},
		Why:        "挂载需要以 root 执行 mount（并追加 fstab），插件进程无 root（ADR-0018）",
	},
	{
		Method:     "sysconfig.disk.umount",
		Command:    "umount",
		SampleArgv: []string{"umount", "/mnt"},
		Why:        "卸载需要以 root 执行 umount，插件进程无 root（ADR-0018）",
	},
	{
		Method:    "sysconfig.sysctl.persist",
		FileClass: "sysctl.conf.d",
		FileDir:   "/etc/sysctl.d/",
		Why:       "持久化内核参数需要 file_write 受控类别写到 /etc/sysctl.d/",
	},
}

// ShapeBlockers 用 SDK 的真实形状表探测每条写通道，返回仍然缺失的条目。
//
// 同一命令形状被多个方法依赖时只报一条（按 Method 去重会丢失信息，故按 Need 去重
// 并在 Why 里带上全部受影响方法），保证 UI 上不出现重复行。
func ShapeBlockers() []Blocker {
	seen := make(map[string]int, len(writeRequirements))
	blockers := make([]Blocker, 0, len(writeRequirements))
	for _, req := range writeRequirements {
		if !requirementMissing(req) {
			continue
		}
		need := blockerNeed(req)
		if index, ok := seen[need]; ok {
			blockers[index].Why += "；同样阻塞 " + req.Method
			continue
		}
		seen[need] = len(blockers)
		blockers = append(blockers, Blocker{
			Kind: blockerKind(req),
			Need: need,
			Why:  req.Why + "；阻塞方法 " + req.Method,
			NextStep: fmt.Sprintf(
				"由内核 owner 在 pkg/pluginapi/rootpolicy.go（命令形状）或 filewrite.go 的 "+
					"FileWritePrefixClasses（文件类别）补齐 %s，新增 ADR 后本插件 bump requires_kore "+
					"并声明对应 root_actions，写能力即自动生效",
				need),
		})
	}
	return blockers
}

// requirementMissing 判定一条要求是否仍未被宿主协议层满足。
//
// 三个依赖独立判定，任一缺失即整条通道不可用：
//  1. 命令形状（有 SampleArgv 时）：交给 SDK 校验一条样例 RootAction；
//  2. file_write 类别（有 FileClass 时）：查 SDK 的类别表；
//  3. 两者都没有 = 配置错误，按 fail-closed 判缺失。
func requirementMissing(req shapeRequirement) bool {
	if len(req.SampleArgv) > 0 && commandShapeMissing(req) {
		return true
	}
	if req.FileClass != "" {
		if _, ok := pluginapi.FileWritePrefixClasses[req.FileClass]; !ok {
			return true
		}
	}
	return len(req.SampleArgv) == 0 && req.FileClass == ""
}

// commandShapeMissing 用 SDK 校验样例 argv 是否落在受控形状内。
func commandShapeMissing(req shapeRequirement) bool {
	action := pluginapi.RootAction{
		ID:       "shape-probe",
		Argv:     req.SampleArgv,
		TimeoutS: 10,
	}
	return pluginapi.ValidateRootAction(action) != nil
}

// blockerKind 归类缺口，供 UI 分组展示。
func blockerKind(req shapeRequirement) string {
	if len(req.SampleArgv) > 0 {
		return "root_action_shape"
	}
	return "file_write_class"
}

// blockerNeed 给出人话的缺失条目名。
func blockerNeed(req shapeRequirement) string {
	parts := make([]string, 0, 2)
	if len(req.SampleArgv) > 0 {
		parts = append(parts, "命令形状 "+req.Command)
	}
	if req.FileClass != "" {
		parts = append(parts, "文件类别 "+req.FileClass)
	}
	if len(parts) == 0 {
		return req.Method
	}
	return strings.Join(parts, " + ")
}

// Writable 报告某写方法当前是否具备写入通道；第二个返回值是不可写原因。
//
// 所有写方法都经这一个出口，保证「一处判定、全站一致」——不会出现某个方法
// 自己偷偷放行。未知方法 fail-closed。
func Writable(method string) (bool, string) {
	for _, req := range writeRequirements {
		if req.Method != method {
			continue
		}
		if requirementMissing(req) {
			return false, req.Why + "。当前宿主协议层尚未提供该受控通道，插件已按要求拒绝执行" +
				"而不是伪造成功；请在内核补齐后升级本插件（详见 sysconfig.capabilities 的 blockers）"
		}
		return true, ""
	}
	return false, "该方法未登记写通道要求，按 fail-closed 拒绝执行"
}

// readMethods 是全部只读方法清单（capabilities 与自检共用一份事实来源）。
var readMethods = []string{
	"sysconfig.overview",
	"sysconfig.hostname.get",
	"sysconfig.timezone.get",
	"sysconfig.swap.get",
	"sysconfig.hosts.get",
	"sysconfig.sysctl.get",
	"sysconfig.disk.list",
	"sysconfig.capabilities",
}

// writeMethods 是全部写方法清单。
var writeMethods = []string{
	"sysconfig.hostname.set",
	"sysconfig.timezone.set",
	"sysconfig.swap.set",
	"sysconfig.hosts.set",
	"sysconfig.sysctl.set",
	"sysconfig.sysctl.persist",
	"sysconfig.disk.mount",
	"sysconfig.disk.umount",
}

// capabilitiesReport 汇总当前可用性：只读恒可用，写按闸门判定。
func capabilitiesReport(pluginID, version string, root bool) Capabilities {
	methods := make([]MethodCapability, 0, len(readMethods)+len(writeMethods))
	for _, method := range readMethods {
		methods = append(methods, MethodCapability{Method: method, Effect: "read", Available: true})
	}
	for _, method := range writeMethods {
		ok, reason := Writable(method)
		methods = append(methods, MethodCapability{
			Method: method, Effect: "write", Available: ok, Reason: reason,
		})
	}
	return Capabilities{
		PluginID: pluginID,
		Version:  version,
		Root:     root,
		Methods:  methods,
		Blockers: ShapeBlockers(),
	}
}

// IsRoot 报告当前进程是否以 uid 0 运行。
//
// 用 os.Geteuid 而不是解析 /proc：零依赖且不可被环境变量伪造。
func IsRoot() bool { return os.Geteuid() == 0 }

// IsLinux 报告是否 Linux 平台（e2e 与前端能力展示共用）。
func IsLinux() bool { return isLinuxRuntime() }
