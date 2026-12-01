package sysconfig

import (
	"sort"
	"strings"
)

// 本文件是内核参数的读取与**白名单**定义。
//
// 白名单的取舍（安全第一）：
//   - 只收录「调性能/调行为、不会让内核失稳或提权」的键；
//   - 无条件拒绝 kernel.* 整族（含 kernel.core_pattern —— 那是经典的提权面：
//     改它配合崩溃进程即可让内核以 root 执行任意程序）、vm.overcommit_memory
//     以上、net.ipv4.ip_forward 这类改变转发拓扑的键也不在白名单内；
//   - 白名单是**唯一可写集合**，不在表内的键连校验都不通过（fail-closed）。
//
// 读取走 /proc/sys/<a>/<b>/<c>（点转斜杠），全程只读。

// sysctlSpec 是白名单里的一项：键 + 中文说明 + 值形状。
type sysctlSpec struct {
	// Key 是点分参数名。
	Key string
	// Description 是面向用户的一行说明（不出现内部术语）。
	Description string
	// Min / Max 是整数型参数的合法区间；都为零表示不限（如字符串型）。
	Min int64
	Max int64
	// Pattern 是取值形状描述（用于错误提示），如 "整数" / "0 或 1"。
	Pattern string
}

// sysctlAllowlist 是**唯一**允许写入的内核参数集合。
//
// 每一条都满足：宿主通用、影响可逆、不改变安全边界（不开转发、不改 core dump、
// 不动 panic 行为）。危险族（kernel.* / vm.overcommit / net.ipv4.ip_forward /
// net.ipv4.conf.*.route_localnet 等）一律不入表。
var sysctlAllowlist = []sysctlSpec{
	{Key: "net.core.somaxconn", Description: "TCP 监听队列上限：高并发 Web 服务常调大",
		Min: 128, Max: 65535, Pattern: "128–65535 的整数"},
	{Key: "net.core.netdev_max_backlog", Description: "网卡收包队列上限：丢包时调大",
		Min: 1000, Max: 65536, Pattern: "1000–65536 的整数"},
	{Key: "net.ipv4.tcp_max_syn_backlog", Description: "SYN 半连接队列上限：抗小规模 SYN 洪泛",
		Min: 128, Max: 65535, Pattern: "128–65535 的整数"},
	{Key: "net.ipv4.tcp_fin_timeout", Description: "FIN_WAIT2 超时秒数：短连接多时调小",
		Min: 5, Max: 120, Pattern: "5–120 的整数"},
	{Key: "net.ipv4.tcp_tw_reuse", Description: "允许复用 TIME_WAIT 连接（仅出向）",
		Min: 0, Max: 1, Pattern: "0 或 1"},
	{Key: "net.ipv4.ip_local_port_range", Description: "本地临时端口范围：两个整数，空格分隔",
		Min: 0, Max: 0, Pattern: "两个端口号，如 10240 65000"},
	{Key: "net.ipv6.bindv6only", Description: "IPv6 套接字是否只收 IPv6 连接",
		Min: 0, Max: 1, Pattern: "0 或 1"},
	{Key: "vm.swappiness", Description: "换出倾向（0–100）：越小越少用 Swap",
		Min: 0, Max: 100, Pattern: "0–100 的整数"},
	{Key: "vm.vfs_cache_pressure", Description: "回收 inode/dentry 缓存的倾向",
		Min: 1, Max: 1000, Pattern: "1–1000 的整数"},
	{Key: "vm.dirty_ratio", Description: "脏页占内存上限百分比（触发同步写）",
		Min: 1, Max: 80, Pattern: "1–80 的整数"},
	{Key: "vm.dirty_background_ratio", Description: "脏页后台回写阈值百分比",
		Min: 1, Max: 50, Pattern: "1–50 的整数"},
	{Key: "fs.file-max", Description: "系统级最大打开文件句柄数",
		Min: 1024, Max: 2097152, Pattern: "1024–2097152 的整数"},
	{Key: "fs.inotify.max_user_watches", Description: "单用户 inotify 监视数上限",
		Min: 8192, Max: 1048576, Pattern: "8192–1048576 的整数"},
	{Key: "net.ipv4.icmp_echo_ignore_broadcasts", Description: "忽略广播 ICMP 回显（防放大攻击）",
		Min: 0, Max: 1, Pattern: "0 或 1"},
}

// sysctlByKey 是白名单的索引视图。
var sysctlByKey = func() map[string]sysctlSpec {
	index := make(map[string]sysctlSpec, len(sysctlAllowlist))
	for _, spec := range sysctlAllowlist {
		index[spec.Key] = spec
	}
	return index
}()

// AllowlistKeys 返回排序后的白名单键（供 info 输出与测试断言）。
func AllowlistKeys() []string {
	keys := make([]string, 0, len(sysctlAllowlist))
	for _, spec := range sysctlAllowlist {
		keys = append(keys, spec.Key)
	}
	sort.Strings(keys)
	return keys
}

// sysctlPath 把点分键转成 /proc/sys 下的路径。
//
// 只对已通过白名单的键调用，因此不需要额外的路径注入防护；
// 但函数本身仍拒绝含 .. 或非 [a-z0-9_.-] 的键，作为第二道防线。
func sysctlPath(root, key string) (string, bool) {
	if key == "" || strings.Contains(key, "..") {
		return "", false
	}
	for i := 0; i < len(key); i++ {
		c := key[i]
		ok := (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '.' || c == '_' || c == '-'
		if !ok {
			return "", false
		}
	}
	return root + "proc/sys/" + strings.ReplaceAll(key, ".", "/"), true
}

// sysctlParam 读取单个参数并组装对外结构；读不到时 Value 为空串（前端显示「不可读」）。
func sysctlParam(root, key string) SysctlParam {
	spec, allowed := sysctlByKey[key]
	param := SysctlParam{Key: key, Writable: allowed}
	if allowed {
		param.Description = spec.Description
		param.PersistPath = "/etc/sysctl.d/kore-sysconfig-" + strings.ReplaceAll(key, ".", "-") + ".conf"
	}
	if path, ok := sysctlPath(root, key); ok {
		param.Value = readTrim(path)
	}
	return param
}

// sysctlResult 组装完整读取结果（白名单项 + 若干额外只读观测项）。
//
// 观测项（如 vm.overcommit_memory）只读展示、不进白名单——让用户看得见现状，
// 但不能通过本插件改它。
func sysctlResult(root string) SysctlResult {
	observed := []string{
		"net.ipv4.ip_forward",
		"vm.overcommit_memory",
		"kernel.pid_max",
		"kernel.threads-max",
	}
	params := make([]SysctlParam, 0, len(sysctlAllowlist)+len(observed))
	for _, spec := range sysctlAllowlist {
		params = append(params, sysctlParam(root, spec.Key))
	}
	for _, key := range observed {
		param := sysctlParam(root, key)
		param.Writable = false
		if param.Description == "" {
			param.Description = "只读观测项（不在可写白名单内）"
		}
		params = append(params, param)
	}
	sort.SliceStable(params, func(i, j int) bool { return params[i].Key < params[j].Key })
	return SysctlResult{
		Params:     params,
		Allowlist:  AllowlistKeys(),
		PersistDir: "/etc/sysctl.d/",
	}
}

// validateSysctlValue 校验一个白名单参数的取值；返回空串表示合法。
//
// 整数参数按 Min/Max 判区间；ip_local_port_range 单独处理（两个端口，前者 < 后者）；
// 其余按 Pattern 给出人话提示。
func validateSysctlValue(key, value string) string {
	spec, ok := sysctlByKey[key]
	if !ok {
		return "参数 " + key + " 不在可写白名单内（危险参数一律拒绝，如 kernel.* 整族）"
	}
	value = strings.TrimSpace(value)
	if value == "" {
		return "参数 " + key + " 的值不能为空"
	}
	if key == "net.ipv4.ip_local_port_range" {
		fields := strings.Fields(value)
		if len(fields) != 2 {
			return "net.ipv4.ip_local_port_range 需要两个端口号（空格分隔），如 10240 65000"
		}
		low, okLow := parsePort(fields[0])
		high, okHigh := parsePort(fields[1])
		if !okLow || !okHigh {
			return "端口必须是 1–65535 的整数"
		}
		if low >= high {
			return "起始端口必须小于结束端口"
		}
		return ""
	}
	number, okNum := parseInt64(value)
	if !okNum {
		return "参数 " + key + " 需要" + spec.Pattern + "，实际是 " + value
	}
	if spec.Max > 0 || spec.Min > 0 {
		if number < spec.Min || number > spec.Max {
			return "参数 " + key + " 需要" + spec.Pattern + "，实际是 " + value
		}
	}
	return ""
}
