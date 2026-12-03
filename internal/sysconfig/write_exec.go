package sysconfig

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"strings"
	"time"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// 本文件是 sysconfig 写动作的真实执行面（ADR-0018 / ADR-0073）。
//
// 执行路径只有两条：
//   - root 直跑：自身已是 uid 0，直接 exec 同一组 argv；
//   - 非 root：经内核 root-action 通道（actionID 必须已在 info.json 声明）。
//
// 两条路径之后都必须回读宿主状态；命令退出 0 不等于生效，回读不符即报
// E_UPSTREAM（ErrNotApplied），绝不伪成功。

// execTimeout 是单次写动作的执行预算（内核声明 timeout_s=60 的保守值）。
const execTimeout = 45 * time.Second

// writeReceipt 是写动作成功后的结构化回执（字段显式，G-24）。
type writeReceipt struct {
	// Method 是方法名。
	Method string `json:"method"`
	// Applied 恒为 true（未生效会走错误路径）。
	Applied bool `json:"applied"`
	// Observed 是回读到的宿主状态（键随方法而定）。
	Observed map[string]string `json:"observed"`
	// Output 是命令输出前 512 字符。
	Output string `json:"output,omitempty"`
}

// execRoot 执行一个受控动作：root 直跑或经内核通道，返回 stdout。
func (r *Runtime) execRoot(actionID string, args []string) (string, *pluginapi.Error) {
	if r.isRoot() {
		argv, ok := rootArgv(actionID, args)
		if !ok {
			return "", internalErr("未知的受控动作：" + actionID)
		}
		ctx, cancel := context.WithTimeout(context.Background(), execTimeout)
		defer cancel()
		out, err := exec.CommandContext(ctx, argv[0], argv[1:]...).CombinedOutput()
		if err != nil {
			return "", upstreamErr("执行 "+strings.Join(argv, " ")+" 失败："+err.Error(),
				strings.TrimSpace(string(out)))
		}
		return strings.TrimSpace(string(out)), nil
	}
	if r.opts.RootAction == nil {
		return "", &pluginapi.Error{
			Code:    pluginapi.E_NEED_ROOT,
			Message: "当前进程非 root 且内核未注入 root-action 通道",
		}
	}
	out, code, err := r.opts.RootAction(actionID, args, "")
	if err != nil {
		return "", &pluginapi.Error{
			Code:    pluginapi.E_NEED_ROOT,
			Message: "调用内核 root-action 失败：" + err.Error(),
		}
	}
	text := strings.TrimSpace(string(out))
	if code != 0 {
		return "", upstreamErr("受控动作 "+actionID+" 退出码 "+itoa(code), text)
	}
	return text, nil
}

// rootArgv 把 actionID 还原为 argv（只在 root 直跑路径使用，参数已经过校验）。
func rootArgv(actionID string, args []string) ([]string, bool) {
	switch actionID {
	case "hostnamectl-set-hostname":
		return []string{"hostnamectl", "set-hostname", args[0]}, true
	case "timedatectl-set-timezone":
		return []string{"timedatectl", "set-timezone", args[0]}, true
	case "sysctl-write":
		return []string{"sysctl", "-w", args[0]}, true
	case "swapon-enable":
		return []string{"swapon", args[0]}, true
	case "swapoff-disable":
		return []string{"swapoff", args[0]}, true
	case "mount-device":
		return []string{"mount", args[0], args[1]}, true
	case "umount-path":
		return []string{"umount", args[0]}, true
	default:
		return nil, false
	}
}

// receipt 生成成功回执。
func (r *Runtime) receipt(method string, observed map[string]string, output string) (json.RawMessage, *pluginapi.Error) {
	return encode(writeReceipt{
		Method: method, Applied: true, Observed: observed, Output: truncateText(output, 512),
	})
}

// verifyHostname 回读 /proc/sys/kernel/hostname。
func (r *Runtime) verifyHostname(expected string) *pluginapi.Error {
	actual := readTrim(r.opts.Root + "proc/sys/kernel/hostname")
	if actual != expected {
		return notApplied("期望主机名为 " + expected + "，回读实际为 " + fallbackText(actual))
	}
	return nil
}

// verifyTimezone 回读当前时区。
func (r *Runtime) verifyTimezone(expected string) *pluginapi.Error {
	actual := timezoneResult(r.opts.Root).Timezone
	if actual != expected {
		return notApplied("期望时区为 " + expected + "，回读实际为 " + fallbackText(actual))
	}
	return nil
}

// verifySysctl 回读 /proc/sys 下的运行时值。
func (r *Runtime) verifySysctl(key, expected string) *pluginapi.Error {
	path := r.opts.Root + "proc/sys/" + strings.ReplaceAll(key, ".", "/")
	actual := strings.Join(strings.Fields(readTrim(path)), " ")
	if actual != strings.Join(strings.Fields(expected), " ") {
		return notApplied("期望 " + key + "=" + expected + "，回读实际为 " + fallbackText(actual))
	}
	return nil
}

// swapActive 报告某交换路径是否在 /proc/swaps 中。
func (r *Runtime) swapActive(path string) bool {
	for _, entry := range parseSwaps(readTrim(r.opts.Root + "proc/swaps")) {
		if entry.path == path {
			return true
		}
	}
	return false
}

// mountActive 报告某挂载点是否出现在 /proc/self/mountinfo 中。
func (r *Runtime) mountActive(mountPoint string) bool {
	data, err := os.ReadFile(r.opts.Root + "proc/self/mountinfo")
	if err != nil {
		return false
	}
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(line)
		if len(fields) >= 5 && fields[4] == mountPoint {
			return true
		}
	}
	return false
}

// upstreamErr 构造执行失败错误（E_UPSTREAM），把命令输出附在 detail。
func upstreamErr(message, output string) *pluginapi.Error {
	detail, _ := json.Marshal(struct {
		Output string `json:"output,omitempty"`
	}{Output: truncateText(output, 512)})
	return &pluginapi.Error{Code: pluginapi.E_UPSTREAM, Message: message, Detail: detail}
}

// notApplied 构造「命令已提交但回读未生效」错误。
func notApplied(message string) *pluginapi.Error {
	return &pluginapi.Error{Code: pluginapi.E_UPSTREAM, Message: "命令已提交但回读未确认生效：" + message}
}

// truncateText 按字符截断。
func truncateText(text string, limit int) string {
	runes := []rune(text)
	if len(runes) <= limit {
		return text
	}
	return string(runes[:limit]) + "…"
}

// fallbackText 避免空值在提示里显示为空白。
func fallbackText(value string) string {
	if strings.TrimSpace(value) == "" {
		return "空"
	}
	return value
}
