package sysconfig

import (
	"os"
	"strings"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// 本文件是 hosts / fstab 受控块写的共用原语。
//
// 内核 `block_write`（ADR-0028 §12）负责「只替换标记块、其余字节逐字保留」，
// 但它的语义是**块体整体替换**：插件每次必须提交该插件块的完整目标内容。
// 因此读侧要先把现有块解析出来，改完再整体回写；标记格式与内核逐字一致：
//
//	# kore:begin <plugin>
//	...
//	# kore:end <plugin>

// blockBegin 返回本插件受控块的起始标记行（与内核 filewrite.BlockBegin 同形）。
func blockBegin(pluginID string) string { return "# kore:begin " + pluginID }

// blockEnd 返回本插件受控块的结束标记行（与内核 filewrite.BlockEnd 同形）。
func blockEnd(pluginID string) string { return "# kore:end " + pluginID }

// extractBlock 返回 content 里本插件受控块内的行。
//
// 返回 found=false 表示文件中还没有本插件的块（等价于空块体）。
// 只做只读定位：块结构异常（多块/未闭合）由内核在写入时拒绝，插件不擅自修复。
func extractBlock(content, pluginID string) ([]string, bool) {
	begin, end := blockBegin(pluginID), blockEnd(pluginID)
	lines := strings.Split(content, "\n")
	start := -1
	for index, raw := range lines {
		trimmed := strings.TrimSpace(raw)
		switch trimmed {
		case begin:
			start = index
		case end:
			if start >= 0 {
				return lines[start+1 : index], true
			}
		}
	}
	return nil, false
}

// hostsBody 把条目渲染为 hosts 块体（每行 `IP hostname...`）。
func hostsBody(entries []hostsWriteEntry) string {
	lines := make([]string, 0, len(entries))
	for _, entry := range entries {
		lines = append(lines, strings.Join(append([]string{entry.IP}, entry.Hostnames...), " "))
	}
	return strings.Join(lines, "\n") + "\n"
}

// hostsWriteEntry 是 hosts.set 的单个条目。
type hostsWriteEntry struct {
	IP        string
	Hostnames []string
}

// blockMatches 校验回读的受控块与期望块体逐行一致（忽略行首尾空白）。
func blockMatches(content, pluginID, expected string) bool {
	actual, found := extractBlock(content, pluginID)
	if !found {
		return false
	}
	want := normalizeBlockLines(expected)
	got := make([]string, 0, len(actual))
	for _, line := range actual {
		if strings.TrimSpace(line) == "" {
			continue
		}
		got = append(got, strings.TrimSpace(line))
	}
	if len(got) != len(want) {
		return false
	}
	for index := range want {
		if got[index] != want[index] {
			return false
		}
	}
	return true
}

// normalizeBlockLines 把块体文本切成非空行并逐行 TrimSpace。
func normalizeBlockLines(body string) []string {
	lines := strings.Split(strings.TrimSpace(body), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		out = append(out, trimmed)
	}
	return out
}

// fstabUpsert 在块体里追加一行；同 device+mountpoint 的旧行先删除（幂等替换）。
func fstabUpsert(body []string, device, mountpoint, line string) []string {
	out := fstabRemove(body, device, mountpoint)
	return append(out, line)
}

// fstabRemove 删除块体里匹配 device 或 mountpoint 的行（两者任一匹配即视为同一条记录）。
func fstabRemove(body []string, device, mountpoint string) []string {
	out := make([]string, 0, len(body))
	for _, raw := range body {
		fields := strings.Fields(strings.TrimSpace(raw))
		if len(fields) >= 2 {
			if (device != "" && fields[0] == device) || (mountpoint != "" && fields[1] == mountpoint) {
				continue
			}
		}
		if strings.TrimSpace(raw) == "" {
			continue
		}
		out = append(out, strings.TrimSpace(raw))
	}
	return out
}

// readHostFile 读取宿主上的目标文件；不存在返回空串（不当作错误）。
func (r *Runtime) readHostFile(relative string) string {
	data, err := os.ReadFile(r.opts.Root + relative)
	if err != nil {
		return ""
	}
	return string(data)
}

// fstabFSTypes / fstabMountOptions 与内核 fstab.lines.v1 的策略保持同一集合。
//
// 插件侧先校验只是为了给出可读的 E_INVALID；真正的安全边界仍是内核校验器。
var (
	fstabFSTypes = map[string]struct{}{
		"ext4": {}, "xfs": {}, "btrfs": {}, "swap": {}, "none": {},
	}
	fstabMountOptions = map[string]struct{}{
		"defaults": {}, "noatime": {}, "nodiratime": {}, "ro": {}, "rw": {},
		"nosuid": {}, "nodev": {}, "noexec": {}, "_netdev": {}, "nofail": {},
	}
)

// validFstabFS 报告文件系统类型是否在内核允许集内。
func validFstabFS(name string) bool {
	_, ok := fstabFSTypes[name]
	return ok
}

// validFstabOptions 报告逗号分隔的挂载选项是否全部在内核允许集内。
func validFstabOptions(options string) bool {
	if strings.TrimSpace(options) == "" {
		return false
	}
	for _, option := range strings.Split(options, ",") {
		if _, ok := fstabMountOptions[option]; !ok {
			return false
		}
	}
	return true
}

// persistFstab 增/删 /etc/fstab 受控块中的一条记录并回读校验。
//
// 返回值：状态串（true / skipped_empty）。当删除导致受控块为空时，内核当前语义
// 不接受空块体（hosts/fstab 内容策略要求 ≥1 行），因此跳过回写并如实告知，而不是
// 让已成功的挂载/卸载操作整体失败。
func (r *Runtime) persistFstab(device, mountpoint, line string, remove bool) (string, *pluginapi.Error) {
	body, _ := extractBlock(r.readHostFile("etc/fstab"), r.opts.PluginID)
	if remove {
		body = fstabRemove(body, device, mountpoint)
		if len(body) == 0 {
			return "skipped_empty", nil
		}
	} else {
		body = fstabUpsert(body, device, mountpoint, line)
	}
	if len(body) > 8 {
		return "", internalErr("fstab 受控块超过 8 条记录，请先手工整理 /etc/fstab 后重试")
	}
	text := strings.Join(body, "\n") + "\n"
	if _, perr := r.execRootFileWrite("fstab-block-write", nil, text); perr != nil {
		return "", perr
	}
	if !blockMatches(r.readHostFile("etc/fstab"), r.opts.PluginID, text) {
		return "", notApplied("/etc/fstab 受控块回读与提交内容不一致")
	}
	return "true", nil
}

// execRootFileWrite 经内核通道执行受控文件写（file_write / block_write 共用）。
//
// 受控文件写只能经内核执行：插件进程即使以 root 独立运行也**不得**自行写宿主 /etc
// （ADR-0018 / ADR-0028）。因此这里没有 root 直跑分支——没有通道就如实拒绝。
func (r *Runtime) execRootFileWrite(actionID string, args []string, content string) (string, *pluginapi.Error) {
	if r.opts.RootAction == nil {
		return "", unsupported("受控文件写需要内核 root-action 通道（KORE_KERNEL_SOCK）；" +
			"插件进程不得自行写宿主 /etc，请确认 kored 以 root 运行并注入通道")
	}
	out, code, err := r.opts.RootAction(actionID, args, content)
	if err != nil {
		return "", &pluginapi.Error{
			Code:    pluginapi.E_UPSTREAM,
			Message: "调用内核受控文件写失败：" + err.Error(),
		}
	}
	text := strings.TrimSpace(string(out))
	if code != 0 {
		return "", upstreamErr("受控文件写 "+actionID+" 退出码 "+itoa(code), text)
	}
	return text, nil
}
