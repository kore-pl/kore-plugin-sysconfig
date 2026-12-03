package sysconfig

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// Options 是 Runtime 的运行期配置；测试注入临时根与假时钟。
type Options struct {
	// Root 是宿主根（生产为 "/"，测试可指向临时目录以喂假 /proc 与 /etc）。
	Root string
	// StateDir 是 KORE_STATE_DIR（插件自管数据目录，零侵入）。
	StateDir string
	// PluginID / Version 是自我标识（来自内嵌清单）。
	PluginID string
	Version  string
	// GOOS 为空时取 runtime.GOOS（测试注入 darwin 验证 E_UNSUPPORTED）。
	GOOS string
	// Now 为空时取 time.Now。
	Now func() time.Time
	// RootUser 覆盖 root 判定（nil 时用 IsRoot）。
	RootUser *bool
	// RootAction 是内核 root-action 通道（KORE_KERNEL_SOCK/TOKEN 齐备时注入）。
	// nil 且非 root 时写动作 fail-closed（E_NEED_ROOT），不伪成功。
	RootAction RootActionFunc
}

// RootActionFunc 是内核 root-action 通道的调用面（ADR-0018）。
//
// content 只用于受控文件写（file_write / block_write）；exec 动作传空串。
// 带正文的请求与 exec 请求走同一端点，由内核按动作声明分派。
type RootActionFunc func(actionID string, args []string, content string) (stdout []byte, exitCode int, err error)

// normalize 填充默认值。
func (o Options) normalize() Options {
	if o.Root == "" {
		o.Root = "/"
	}
	if !strings.HasSuffix(o.Root, "/") {
		o.Root += "/"
	}
	if o.GOOS == "" {
		o.GOOS = runtime.GOOS
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	return o
}

// Runtime 是 sysconfig 全部方法的执行面。
//
// 无状态、无 ticker、无后台 goroutine：每次调用都是「读一次伪文件 + 返回」，
// 满足 G-19（空闲 CPU ≈0 / 无轮询）。
type Runtime struct {
	opts Options
}

// NewRuntime 构造 Runtime。
func NewRuntime(opts Options) *Runtime {
	return &Runtime{opts: opts.normalize()}
}

// isRoot 返回当前是否 root（测试可覆盖）。
func (r *Runtime) isRoot() bool {
	if r.opts.RootUser != nil {
		return *r.opts.RootUser
	}
	return IsRoot()
}

// swapFileLimit 是本插件允许创建的 swap 文件上限：2 GiB。
//
// 上限存在的理由：swap 文件在内存紧张时反而会放大 IO 压力，2 GiB 覆盖绝大多数
// 小内存机器的应急需求；更大的需求应走独立分区而非文件。
const swapFileLimit uint64 = 2 << 30

// dataRoot 返回 swap 文件的落盘根：优先 KORE_STATE_DIR（安装目录内、零侵入），
// 缺失时退回当前工作目录下的 data（不写任何安装目录外路径）。
func (r *Runtime) dataRoot() string {
	if r.opts.StateDir != "" {
		return filepath.Join(r.opts.StateDir, "swap")
	}
	return "data/swap"
}

// Call 执行一个 sysconfig 方法（方法名已是 sysconfig.<verb> 规范形式）。
func (r *Runtime) Call(method string, params json.RawMessage) (json.RawMessage, *pluginapi.Error) {
	if r.opts.GOOS != "linux" {
		return nil, unsupported("sysconfig 插件只在 Linux 提供真实实现（当前 " + r.opts.GOOS +
			"）；macOS / Windows 的等价能力未验证，不做静默降级")
	}
	switch method {
	case "sysconfig.overview":
		return r.callOverview()
	case "sysconfig.hostname.get":
		return r.callHostnameGet()
	case "sysconfig.hostname.set":
		return r.callHostnameSet(params)
	case "sysconfig.timezone.get":
		return r.callTimezoneGet()
	case "sysconfig.timezone.set":
		return r.callTimezoneSet(params)
	case "sysconfig.swap.get":
		return r.callSwapGet()
	case "sysconfig.swap.set":
		return r.callSwapSet(params)
	case "sysconfig.hosts.get":
		return r.callHostsGet()
	case "sysconfig.hosts.set":
		return r.callHostsSet(params)
	case "sysconfig.sysctl.get":
		return r.callSysctlGet()
	case "sysconfig.sysctl.set":
		return r.callSysctlSet(params)
	case "sysconfig.sysctl.persist":
		return r.callSysctlPersist(params)
	case "sysconfig.disk.list":
		return r.callDiskList()
	case "sysconfig.disk.mount":
		return r.callDiskMount(params)
	case "sysconfig.disk.umount":
		return r.callDiskUmount(params)
	case "sysconfig.capabilities":
		return r.callCapabilities()
	default:
		return nil, notFound("未知方法: " + method)
	}
}

// encode 把结果编码为 json.RawMessage。
func encode(v any) (json.RawMessage, *pluginapi.Error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, internalErr("序列化结果失败: " + err.Error())
	}
	return data, nil
}

// decodeParams 校验 params 是 JSON 对象并反序列化。
func decodeParams(raw json.RawMessage, target any) *pluginapi.Error {
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if raw[0] != '{' {
		return invalid("请求参数必须是 JSON 对象，请检查调用格式")
	}
	if err := json.Unmarshal(raw, target); err != nil {
		return invalid("请求参数解析失败，请检查 JSON 格式: " + err.Error())
	}
	return nil
}

// 错误构造器（错误码取自 PLUGIN-PROTOCOL §9）。
func invalid(message string) *pluginapi.Error {
	return &pluginapi.Error{Code: pluginapi.E_INVALID, Message: message}
}

func notFound(message string) *pluginapi.Error {
	return &pluginapi.Error{Code: pluginapi.E_NOTFOUND, Message: message}
}

func internalErr(message string) *pluginapi.Error {
	return &pluginapi.Error{Code: pluginapi.E_INTERNAL, Message: message}
}

// unsupported 是写能力被闸门拦下时的统一错误（E_UNSUPPORTED + 可读下一步）。
func unsupported(message string) *pluginapi.Error {
	return &pluginapi.Error{Code: pluginapi.E_UNSUPPORTED, Message: message}
}

// writeBlocked 把闸门结论转换为 E_UNSUPPORTED：所有写方法共用这一个出口。
func writeBlocked(method string) *pluginapi.Error {
	ok, reason := Writable(method)
	if ok {
		return nil
	}
	return unsupported(reason)
}

// readFileOrEmpty 读文件内容；不存在或不可读返回空串（只读路径一律降级为"空"，不中断整页）。
func (r *Runtime) readFileOrEmpty(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(data)
}
