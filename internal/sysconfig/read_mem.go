package sysconfig

import (
	"bufio"
	"strconv"
	"strings"
)

// 本文件解析 /proc/meminfo 与 /proc/swaps。

// parseMemInfo 把 /proc/meminfo 解析为 key → 字节数（原文件单位是 kB）。
//
// 只保留用得到的键；解析失败的行跳过（内核偶发新增字段不应让整页失败）。
func parseMemInfo(content string) map[string]uint64 {
	const kib = 1024
	values := make(map[string]uint64, 32)
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := scanner.Text()
		key, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		fields := strings.Fields(rest)
		if len(fields) == 0 {
			continue
		}
		amount, err := strconv.ParseUint(fields[0], 10, 64)
		if err != nil {
			continue
		}
		// 单位是 kB 时换算为字节；无单位（如 HugePages_Total 是页数）按原值保存，
		// 这些键不在本插件消费范围内，不影响下面的字段。
		if len(fields) > 1 && strings.EqualFold(fields[1], "kB") {
			amount *= kib
		}
		values[strings.TrimSpace(key)] = amount
	}
	return values
}

// memoryInfo 从 meminfo 组装内存段。
//
// 可用内存取 MemAvailable（内核 3.14+ 提供，已扣除不可回收部分）；
// 老内核没有该字段时退回 MemFree + Buffers + Cached 的经典近似，并且在
// 输出里如实只报可用量——不把近似值说成精确值。
func memoryInfo(mem map[string]uint64, swapTotal, swapUsed uint64) MemoryInfo {
	total := mem["MemTotal"]
	available := mem["MemAvailable"]
	if available == 0 {
		available = mem["MemFree"] + mem["Buffers"] + mem["Cached"]
	}
	info := MemoryInfo{
		TotalBytes:     total,
		AvailableBytes: available,
		SwapTotalBytes: swapTotal,
		SwapUsedBytes:  swapUsed,
	}
	if total > 0 {
		if available <= total {
			info.UsedBytes = total - available
		}
		info.UsedPercent = round1(float64(info.UsedBytes) / float64(total) * 100)
	}
	if swapTotal > 0 {
		info.SwapUsedPercent = round1(float64(swapUsed) / float64(swapTotal) * 100)
	}
	return info
}

// swapEntryRaw 是 /proc/swaps 的一行。
type swapEntryRaw struct {
	path     string
	kind     string
	sizeKiB  uint64
	usedKiB  uint64
	priority int
}

// parseSwaps 解析 /proc/swaps（跳过表头行）。
//
// 格式：Filename Type Size Used Priority（单位 KiB）。
func parseSwaps(content string) []swapEntryRaw {
	entries := make([]swapEntryRaw, 0, 4)
	scanner := bufio.NewScanner(strings.NewReader(content))
	first := true
	for scanner.Scan() {
		if first {
			first = false // 表头
			continue
		}
		fields := strings.Fields(scanner.Text())
		if len(fields) < 5 {
			continue
		}
		size, err := strconv.ParseUint(fields[2], 10, 64)
		if err != nil {
			continue
		}
		used, err := strconv.ParseUint(fields[3], 10, 64)
		if err != nil {
			continue
		}
		priority, _ := strconv.Atoi(fields[4])
		entries = append(entries, swapEntryRaw{
			path:     fields[0],
			kind:     fields[1],
			sizeKiB:  size,
			usedKiB:  used,
			priority: priority,
		})
	}
	return entries
}

// swapResult 把原始 swap 行转换为对外条目并汇总。
func swapResult(raw []swapEntryRaw, swappiness int, dataRoot string, maxFileBytes uint64) SwapResult {
	const kib = 1024
	result := SwapResult{
		Entries:      make([]SwapEntry, 0, len(raw)),
		Swappiness:   swappiness,
		DataRoot:     dataRoot,
		MaxFileBytes: maxFileBytes,
	}
	for _, entry := range raw {
		sizeBytes := entry.sizeKiB * kib
		usedBytes := entry.usedKiB * kib
		result.Entries = append(result.Entries, SwapEntry{
			Path:      entry.path,
			Type:      entry.kind,
			SizeBytes: sizeBytes,
			UsedBytes: usedBytes,
			Priority:  entry.priority,
		})
		result.TotalBytes += sizeBytes
		result.UsedBytes += usedBytes
	}
	return result
}
