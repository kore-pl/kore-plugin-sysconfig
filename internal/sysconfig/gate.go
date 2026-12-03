package sysconfig

import (
	"encoding/json"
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
// 当前状态（2026-12-04，插件 v0.2.0）：
//
//	ADR-0073 增补已在内核发布（pluginapi v0.5.0）：hostnamectl / timedatectl /
//	sysctl / mount / umount / swapon / swapoff 七个形状都带受控 Tail，用户值
//	（主机名 / 时区 / k=v / 设备 / 挂载点 / 交换文件路径）可以安全追加，
//	由内核按形状逐位校验并在受保护单元/关键挂载点上拒绝。
//	本插件已接线全部 8 个写方法：命令类动作经受控 Tail 执行并回读；hosts / fstab
//	持久化经 block_write 单文件受控块写（ADR-0028 §12）；sysctl 持久化经
//	sysctl.conf.d 类别写独立 drop-in。三者都要求内核注入 root-action 通道。
//
// 闸门是**运行时自检**而非硬编码布尔：协议层调用 SDK 的 ValidateRootAction /
// RootCommandPolicies / FileWritePrefixClasses（与内核安装期校验同源），
// 再叠加「本插件是否已实现」与「是否有 root/通道」两层判定，三者齐备才放行。

// shapeRequirement 是一条写通道对宿主协议层的要求。
//
// 本表是**真实自检**而非「内核 ADR 写了就算开放」：SDK 是插件实际链接的版本
// （go.mod 钉 v0.5.0），结论与内核安装期校验同源。绝不因为「内核 ADR 说已扩」就
// 声称能力可用——只有 SDK 真正提供的形状与类别才算数。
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
	// BlockClass 非空时表示依赖一个 block_write 单文件受控块类别（hosts / fstab，ADR-0028 §12）。
	BlockClass string
	// Why 是缺它就不能写的原因。
	Why string
	// NextStep 是可执行的补齐路径（失败原因精确指向 ADR/代码位置）。
	NextStep string
}

// adr0073NextStep 是 ADR-0073 相关缺口的统一下一步口径。
const adr0073NextStep = "需内核按 ADR-0073（kore/docs/DECISIONS/0073-host-admin-root-surface.md）" +
	"发布包含新形状/类别的 pluginapi 版本，本插件 bump SDK 与 requires_kore 后声明 root_actions"

// tailGapNextStep 是「形状已扩但无 Tail 追加面」的精确下一步。
const tailGapNextStep = "需内核按 ADR-0073 §2.1 为对应形状补受控 Tail（每个参数单独形状校验），" +
	"发布新 pluginapi 版本后本插件 bump SDK 并声明 root_actions；只声明固定 argv 会把用户值写死，不是实现"

// writeRequirements 是本插件全部写通道对宿主的要求清单（顺序即 UI 展示顺序）。
//
// 类名口径（ADR-0073 §3.4 / rootpolicy-ext2 §6/§8）：
//   - 内核已落地的类别名是 `sysctl.conf.d`（另有别名 `host.sysctl.d`，同目录同策略）；
//   - 本插件原先用的 `hosts.file` / `swap.fstab.d` 都是**虚构类名**，内核从未收录，
//     且它们的 Dir 只能填 `/etc/`——那会把任意 `/etc/*.conf` 纳入全局写白名单，
//     属真放宽（ADR-0073 §3.4 明确否决）。因此未落地的 hosts/fstab **不再造类名**，
//     统一写作「待内核扩 filewrite 模型」（单文件语义 + 受控块合并 + 块级回滚）。
var writeRequirements = []shapeRequirement{
	{
		Method:     "sysconfig.hostname.set",
		Command:    "hostnamectl",
		SampleArgv: []string{"hostnamectl", "set-hostname", "kore-host"},
		Why: "改主机名需要以 root 执行 hostnamectl set-hostname <name>（ADR-0018），" +
			"且该值必须能由用户传入；当前链接的 pluginapi SDK 无该命令形状/无可用 Tail",
		NextStep: tailGapNextStep,
	},
	{
		Method:     "sysconfig.timezone.set",
		Command:    "timedatectl",
		SampleArgv: []string{"timedatectl", "set-timezone", "Asia/Shanghai"},
		Why: "改时区需要以 root 执行 timedatectl set-timezone <tz>（ADR-0018），" +
			"且时区必须能由用户选择；当前链接的 pluginapi SDK 无该命令形状/无可用 Tail",
		NextStep: tailGapNextStep,
	},
	{
		Method:     "sysconfig.hosts.set",
		BlockClass: "hosts",
		Why: "写 /etc/hosts 需要单文件受控块写（ADR-0028 §12）：只替换 `# kore:begin/end sysconfig`" +
			"之间的内容，写前备份 + 原子写 + 运行时回滚；当前链接的 SDK 未提供 block_write 类别",
		NextStep: "升级到包含 block_write 的 pluginapi（≥ v0.6.0）并让内核装配块写执行面",
	},
	{
		Method:    "sysconfig.sysctl.set",
		FileClass: "sysctl.conf.d",
		FileDir:   "/etc/sysctl.d/",
		Why: "sysctl 白名单键需 `sysctl -w <key>=<value>` 形状且值可由用户传入；持久化还需 " +
			"`sysctl.conf.d` 类别写 /etc/sysctl.d/kore-*.conf（ADR-0073 §3.4）。当前 SDK 两者均不可用",
		NextStep: adr0073NextStep + "；命令侧另需受控 Tail",
	},
	{
		Method:     "sysconfig.swap.set",
		Command:    "swapon",
		SampleArgv: []string{"swapon", "/var/lib/kore/swapfile"},
		BlockClass: "fstab",
		Why: "启停 swap 需 root 执行 swapon/swapoff <path>（ADR-0018），持久化需 /etc/fstab 受控块写" +
			"（ADR-0028 §12）；当前链接的 SDK 未同时提供命令形状与 block_write 类别",
		NextStep: tailGapNextStep + "；fstab 持久化另需 block_write（pluginapi ≥ v0.6.0）",
	},
	{
		Method:     "sysconfig.disk.mount",
		Command:    "mount",
		SampleArgv: []string{"mount", "/dev/sdb1", "/mnt"},
		BlockClass: "fstab",
		Why: "挂载需以 root 执行 mount <dev> <dir>（ADR-0018），持久化需 /etc/fstab 受控块写" +
			"（ADR-0028 §12）",
		NextStep: tailGapNextStep + "；fstab 持久化另需 block_write（pluginapi ≥ v0.6.0）",
	},
	{
		Method:     "sysconfig.disk.umount",
		Command:    "umount",
		SampleArgv: []string{"umount", "/mnt"},
		BlockClass: "fstab",
		Why: "卸载需以 root 执行 umount <dir>（ADR-0018），移除持久化记录需 /etc/fstab 受控块写" +
			"（ADR-0028 §12）",
		NextStep: tailGapNextStep + "；fstab 持久化另需 block_write（pluginapi ≥ v0.6.0）",
	},
	{
		Method:    "sysconfig.sysctl.persist",
		FileClass: "sysctl.conf.d",
		FileDir:   "/etc/sysctl.d/",
		Why: "持久化内核参数需要 `sysctl.conf.d` 类别写 /etc/sysctl.d/kore-*.conf" +
			"（ADR-0073 §3.4，目录本就在 AllowedPrefixesV1 内，不扩大写边界）；当前链接的 SDK 类别表没有它",
		NextStep: adr0073NextStep,
	},
}

// ShapeBlockers 用 SDK 的真实形状表探测每条写通道，返回仍然缺失的条目。
//
// 同一缺口按 Need 去重； hosts/fstab 没有虚构类名，Need 明确写「待内核扩 filewrite 模型」。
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
			Kind:     blockerKind(req),
			Need:     need,
			Why:      req.Why + "；阻塞方法 " + req.Method,
			NextStep: req.NextStep,
		})
	}
	return blockers
}

// requirementMissing 判定一条要求是否仍未被宿主协议层满足。
//
// 四个依赖独立判定，任一缺失即整条通道不可用：
//  1. 命令形状（有 SampleArgv 时）：声明 argv 必须过 SDK 校验；
//  2. 受控 Tail（动态值通道）：该命令必须至少有一条形状允许追加参数——
//     ADR-0073 新增的 7 个命令全部 Tail=0（rootpolicy-ext2 §2），
//     因此即使命令名进表也不能把用户值安全传给内核；
//  3. file_write 类别（有 FileClass 时）：查 SDK 的类别表；
//  4. 两者都没有 = 纯文件语义缺口，按 fail-closed 判缺失。
func requirementMissing(req shapeRequirement) bool {
	if len(req.SampleArgv) > 0 {
		if commandShapeMissing(req) || commandTailMissing(req.Command) {
			return true
		}
	}
	if req.FileClass != "" {
		if _, ok := pluginapi.FileWritePrefixClasses[req.FileClass]; !ok {
			return true
		}
	}
	if req.BlockClass != "" {
		if _, ok := pluginapi.FileBlockClasses[req.BlockClass]; !ok {
			return true
		}
	}
	return len(req.SampleArgv) == 0 && req.FileClass == "" && req.BlockClass == ""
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

// commandTailMissing 报告一个命令是否**完全没有**可追加参数的形状。
//
// 为什么必须有这一层：exec 动作的 argv 在 info.json 里写死，用户值只能走请求 args。
// 内核执行路径是 `append(action.Argv, req.Args...)` 再 ValidateRootAppendedArgv；
// 若形状 Tail 为空，任何用户值都会在执行期被 E_INVALID 拒绝。此时若只按命令名
// 放行，插件只能把值写死在声明里（伪实现）。因此这里直接判「不可用」。
func commandTailMissing(command string) bool {
	policy, ok := pluginapi.RootCommandPolicies[command]
	if !ok {
		return true
	}
	for _, pattern := range policy.Patterns {
		if len(pattern.Tail) > 0 {
			return false
		}
	}
	return true
}

// blockerKind 归类缺口，供 UI 分组展示。
//
// 四类互不重叠：
//   - root_action_tail：命令已进形状表，但没有受控 Tail（用户值传不进去）；
//   - root_action_shape：命令本身还不在形状表内；
//   - file_write_class：需要的是一个**真实存在约定**的 file_write 类别，但 SDK 尚未收录；
//   - file_write_model：连文件模型都没有（固定单文件 / 受控块合并），需先扩内核 filewrite。
func blockerKind(req shapeRequirement) string {
	if len(req.SampleArgv) > 0 {
		if _, ok := pluginapi.RootCommandPolicies[req.Command]; ok && !commandShapeMissing(req) {
			return "root_action_tail"
		}
		return "root_action_shape"
	}
	if req.BlockClass != "" {
		return "block_write_class"
	}
	if req.FileClass != "" {
		return "file_write_class"
	}
	return "file_write_model"
}

// blockerNeed 给出人话的缺失条目名；未落地类别不再虚构类名。
func blockerNeed(req shapeRequirement) string {
	parts := make([]string, 0, 2)
	if len(req.SampleArgv) > 0 {
		if commandTailMissing(req.Command) {
			parts = append(parts, "命令形状 "+req.Command+"（含受控 Tail）")
		} else {
			parts = append(parts, "命令形状 "+req.Command)
		}
	}
	if req.FileClass != "" {
		parts = append(parts, "文件类别 "+req.FileClass)
	}
	if req.BlockClass != "" {
		parts = append(parts, "受控块类别 "+req.BlockClass)
	}
	if len(parts) == 0 {
		if len(req.SampleArgv) > 0 {
			return "命令形状 " + req.Command + "（含受控 Tail）"
		}
		return "文件模型：待内核提供 block_write（单文件/块合并 + 块级回滚）"
	}
	return strings.Join(parts, " + ")
}

// writeImplemented 报告本插件是否为该方法接线了真实执行路径。
//
// 为什么与 Writable 分开：宿主协议层具备形状/类别 ≠ 插件已经实现了执行。
// 当前 8 个写方法均已接线；新增方法必须先在这里登记，否则仍按「未实现」如实拒绝。
var writeImplemented = map[string]bool{
	"sysconfig.hostname.set":   true,
	"sysconfig.timezone.set":   true,
	"sysconfig.swap.set":       true,
	"sysconfig.hosts.set":      true,
	"sysconfig.sysctl.set":     true,
	"sysconfig.sysctl.persist": true,
	"sysconfig.disk.mount":     true,
	"sysconfig.disk.umount":    true,
}

// writeBlocked 是写方法的统一闸门：协议层形状 + 本插件实现 + 提权通道三者齐备才放行。
//
// 不可用原因按层分叉（用户据此知道该改什么）：
//   - 协议层缺形状/类别 → E_UNSUPPORTED（升级内核）；
//   - 插件未实现 → E_UNSUPPORTED（升级插件）；
//   - 非 root 且无通道 → E_NEED_ROOT（确认 kored 以 root 运行）。
func (r *Runtime) writeBlocked(method string) *pluginapi.Error {
	ok, reason := Writable(method)
	if !ok {
		return unsupported(reason)
	}
	if !writeImplemented[method] {
		return unsupported(method + " 需要受控文件写通道（受控块合并 + 块级回滚），" +
			"本版本尚未接线；当前只提供运行时修改，持久化请在宿主终端完成")
	}
	if !r.isRoot() && r.opts.RootAction == nil {
		return &pluginapi.Error{
			Code:    pluginapi.E_NEED_ROOT,
			Message: method + " 需要宿主 root 权限：当前进程非 root 且内核未注入 root-action 通道",
			Detail: func() json.RawMessage {
				detail, _ := json.Marshal(struct {
					Hint string `json:"hint"`
				}{Hint: "请确认 kored 以 root 运行并升级到包含 ADR-0073 Tail 的内核版本；本条未执行"})
				return detail
			}(),
		}
	}
	return nil
}

// writeAvailable 是只读页展示写能力用的判定：把闸门结论压成 (是否可用, 原因)。
func (r *Runtime) writeAvailable(method string) (bool, string) {
	if perr := r.writeBlocked(method); perr != nil {
		return false, perr.Message
	}
	return true, ""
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
			return false, req.Why + "。当前链接的 SDK 无法提供该受控通道，插件如实拒绝执行" +
				"而不是伪造成功；补齐路径：" + req.NextStep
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
func capabilitiesReport(pluginID, version string, root, hasChannel bool) Capabilities {
	methods := make([]MethodCapability, 0, len(readMethods)+len(writeMethods))
	for _, method := range readMethods {
		methods = append(methods, MethodCapability{Method: method, Effect: "read", Available: true})
	}
	for _, method := range writeMethods {
		ok, reason := Writable(method)
		if ok && !writeImplemented[method] {
			ok, reason = false, method+" 需要受控文件写通道，本版本尚未接线"
		}
		if ok && !root && !hasChannel {
			ok, reason = false, "需要宿主 root 权限：当前进程非 root 且内核未注入 root-action 通道"
		}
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
