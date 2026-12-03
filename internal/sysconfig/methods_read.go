package sysconfig

import (
	"encoding/json"

	"github.com/pengtang1024/kore/pkg/pluginapi"
)

// 本文件是**只读方法**的实现：全部经 /proc 与 /etc 读取，无副作用、无 root 依赖。

// callOverview 汇总 sysinfo.overview。
func (r *Runtime) callOverview() (json.RawMessage, *pluginapi.Error) {
	root := r.opts.Root
	swapEntries := parseSwaps(readTrim(root + "proc/swaps"))
	var swapTotal, swapUsed uint64
	const kib = 1024
	for _, entry := range swapEntries {
		swapTotal += entry.sizeKiB * kib
		swapUsed += entry.usedKiB * kib
	}
	mem := parseMemInfo(readTrim(root + "proc/meminfo"))
	cpu := cpuInfo(root, r.opts.GOOS)
	load := parseLoadAvg(readTrim(root+"proc/loadavg"), cpu.Cores)

	overview := Overview{
		Host:        hostInfo(root),
		CPU:         cpu,
		Memory:      memoryInfo(mem, swapTotal, swapUsed),
		Disks:       diskUsages(root),
		Load:        load,
		CollectedAt: r.opts.Now().Format(rfc3339),
	}
	return encode(overview)
}

// rfc3339 是统一时间格式（避免各处字面量漂移）。
const rfc3339 = "2006-01-02T15:04:05Z07:00"

// callHostnameGet 读主机名。
func (r *Runtime) callHostnameGet() (json.RawMessage, *pluginapi.Error) {
	hostname := readTrim(r.opts.Root + "proc/sys/kernel/hostname")
	result := HostnameResult{Hostname: hostname}
	if dot := indexByte(hostname, '.'); dot > 0 {
		result.FQDN = hostname
	}
	ok, reason := r.writeAvailable("sysconfig.hostname.set")
	result.Writable = ok
	if !ok {
		result.BlockedReason = reason
	}
	return encode(result)
}

// indexByte 是 strings.IndexByte 的内联包装（避免为一个调用引入 strings）。
func indexByte(s string, c byte) int {
	for i := 0; i < len(s); i++ {
		if s[i] == c {
			return i
		}
	}
	return -1
}

// callTimezoneGet 读时区与 NTP 状态。
func (r *Runtime) callTimezoneGet() (json.RawMessage, *pluginapi.Error) {
	result := timezoneResult(r.opts.Root)
	ok, reason := r.writeAvailable("sysconfig.timezone.set")
	result.Writable = ok
	if !ok {
		result.BlockedReason = reason
	}
	return encode(result)
}

// callSwapGet 读 swap 清单与 swappiness。
func (r *Runtime) callSwapGet() (json.RawMessage, *pluginapi.Error) {
	root := r.opts.Root
	swappiness := -1
	if raw := readTrim(root + "proc/sys/vm/swappiness"); raw != "" {
		if value, ok := parseInt64(raw); ok {
			swappiness = int(value)
		}
	}
	result := swapResult(parseSwaps(readTrim(root+"proc/swaps")), swappiness,
		r.dataRoot(), swapFileLimit)
	ok, reason := r.writeAvailable("sysconfig.swap.set")
	result.Writable = ok
	if !ok {
		result.BlockedReason = reason
	}
	return encode(result)
}

// callHostsGet 读 /etc/hosts。
func (r *Runtime) callHostsGet() (json.RawMessage, *pluginapi.Error) {
	root := r.opts.Root
	const hostsPath = "etc/hosts"
	content := r.readFileOrEmpty(root + hostsPath)
	entries, managed := parseHosts(content)

	raw := content
	truncated := false
	if len(raw) > maxHostsRawBytes {
		raw = raw[:maxHostsRawBytes]
		truncated = true
	}
	result := HostsResult{
		Entries:      entries,
		Total:        len(entries),
		ManagedCount: managed,
		Raw:          raw,
		Truncated:    truncated,
		Path:         "/" + hostsPath,
	}
	ok, reason := r.writeAvailable("sysconfig.hosts.set")
	result.Writable = ok
	if !ok {
		result.BlockedReason = reason
	}
	return encode(result)
}

// callSysctlGet 读内核参数。
func (r *Runtime) callSysctlGet() (json.RawMessage, *pluginapi.Error) {
	result := sysctlResult(r.opts.Root)
	ok, reason := r.writeAvailable("sysconfig.sysctl.set")
	result.Writable = ok
	if !ok {
		result.BlockedReason = reason
	}
	return encode(result)
}

// callDiskList 列挂载与未挂载候选。
func (r *Runtime) callDiskList() (json.RawMessage, *pluginapi.Error) {
	root := r.opts.Root
	mounts := diskUsages(root)
	swapPaths := make([]string, 0, 4)
	for _, entry := range parseSwaps(readTrim(root + "proc/swaps")) {
		swapPaths = append(swapPaths, entry.path)
	}
	result := DiskListResult{
		Mounts:     mounts,
		Candidates: diskCandidates(root, mounts, swapPaths),
		FstabPath:  "/etc/fstab",
	}
	ok, reason := r.writeAvailable("sysconfig.disk.mount")
	result.Writable = ok
	if !ok {
		result.BlockedReason = reason
	}
	return encode(result)
}

// callCapabilities 返回当前可用性矩阵（前端据此禁用写操作并给出原因）。
func (r *Runtime) callCapabilities() (json.RawMessage, *pluginapi.Error) {
	return encode(capabilitiesReport(r.opts.PluginID, r.opts.Version, r.isRoot(), r.opts.RootAction != nil))
}
