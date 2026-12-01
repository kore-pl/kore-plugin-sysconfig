package sysconfig

import (
	"bufio"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"syscall"
)

// 本文件读挂载表与分区表：
//   - /proc/mounts → 挂载点、设备、fs 类型、选项（真实生效的挂载状态）
//   - /proc/partitions → 块设备候选（已发现但未挂载）
//
// 大小统计走 statfs（只读系统调用）；对 proc / sysfs 等假文件系统 statfs 会给出
// 无意义数字，故用 skipStatFS 过滤，并把 StatsAvailable 置 false 让前端显示「不可读」。

// pseudoFSTypes 是不做容量统计的假文件系统（容量无意义，统计出来是噪声）。
var pseudoFSTypes = map[string]struct{}{
	"proc": {}, "sysfs": {}, "devtmpfs": {}, "devpts": {}, "tmpfs": {},
	"cgroup": {}, "cgroup2": {}, "pstore": {}, "securityfs": {}, "debugfs": {},
	"tracefs": {}, "configfs": {}, "fusectl": {}, "mqueue": {}, "hugetlbfs": {},
	"binfmt_misc": {}, "autofs": {}, "bpf": {}, "overlay": {}, "squashfs": {},
	"ramfs": {}, "nsfs": {}, "efivarfs": {},
}

// mountRaw 是 /proc/mounts 的一行。
type mountRaw struct {
	device  string
	mount   string
	fstype  string
	options []string
}

// parseMounts 解析 /proc/mounts。
//
// 字段：device mountpoint fstype options dump pass。mountpoint 与 device 中的
// 八进制转义（\040 空格、\011 tab、\012 换行、\134 反斜杠）按内核约定还原。
func parseMounts(content string) []mountRaw {
	mounts := make([]mountRaw, 0, 32)
	scanner := bufio.NewScanner(strings.NewReader(content))
	scanner.Buffer(make([]byte, 0, 64*1024), 64*1024)
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 {
			continue
		}
		var options []string
		for _, option := range strings.Split(fields[3], ",") {
			if option != "" {
				options = append(options, option)
			}
		}
		mounts = append(mounts, mountRaw{
			device:  unescapeMountField(fields[0]),
			mount:   unescapeMountField(fields[1]),
			fstype:  fields[2],
			options: options,
		})
	}
	return mounts
}

// unescapeMountField 还原 /proc/mounts 的八进制转义。
func unescapeMountField(value string) string {
	if !strings.Contains(value, `\`) {
		return value
	}
	var b strings.Builder
	b.Grow(len(value))
	for i := 0; i < len(value); i++ {
		if value[i] == '\\' && i+3 < len(value) {
			if code, err := strconv.ParseUint(value[i+1:i+4], 8, 8); err == nil {
				b.WriteByte(byte(code))
				i += 3
				continue
			}
		}
		b.WriteByte(value[i])
	}
	return b.String()
}

// statfsUsage 统计挂载点容量；root 参数使测试可注入临时目录。
//
// 失败（权限不足 / 挂载点已消失 / 假文件系统）返回 StatsAvailable=false，
// 不把失败伪装成 0 字节——那会让用户在"磁盘满"时看到 0% 而误判。
func statfsUsage(mountPoint string, fstype string, readonly bool, options []string) DiskUsage {
	usage := DiskUsage{
		MountPoint:   mountPoint,
		FSType:       fstype,
		ReadOnly:     readonly,
		MountOptions: options,
	}
	if _, pseudo := pseudoFSTypes[fstype]; pseudo {
		return usage
	}
	var stat syscall.Statfs_t
	if err := syscall.Statfs(mountPoint, &stat); err != nil {
		return usage
	}
	blockSize := uint64(stat.Bsize)
	total := stat.Blocks * blockSize
	// 可用空间用 Bavail（非特权用户可用），与 df 默认口径一致。
	available := stat.Bavail * blockSize
	used := (stat.Blocks - stat.Bfree) * blockSize
	if stat.Blocks < stat.Bfree {
		used = 0
	}
	usage.TotalBytes = total
	usage.AvailableBytes = available
	usage.UsedBytes = used
	usage.StatsAvailable = true
	if total > 0 {
		usage.UsedPercent = round1(float64(used) / float64(total) * 100)
	}
	return usage
}

// diskUsages 组装挂载清单（带容量），按挂载点字典序稳定排序。
func diskUsages(root string) []DiskUsage {
	mounts := parseMounts(readTrim(root + "proc/mounts"))
	usages := make([]DiskUsage, 0, len(mounts))
	for _, mount := range mounts {
		readonly := false
		for _, option := range mount.options {
			if option == "ro" {
				readonly = true
				break
			}
		}
		usage := statfsUsage(mount.mount, mount.fstype, readonly, mount.options)
		usage.Device = mount.device
		usages = append(usages, usage)
	}
	sort.SliceStable(usages, func(i, j int) bool { return usages[i].MountPoint < usages[j].MountPoint })
	return usages
}

// parsePartitions 解析 /proc/partitions：
// "major minor  #blocks  name" → 设备名与字节数（跳过表头）。
func parsePartitions(content string) map[string]uint64 {
	const kib = 1024
	sizes := make(map[string]uint64, 16)
	scanner := bufio.NewScanner(strings.NewReader(content))
	first := true
	for scanner.Scan() {
		if first {
			first = false
			continue
		}
		fields := strings.Fields(scanner.Text())
		if len(fields) < 4 {
			continue
		}
		blocks, err := strconv.ParseUint(fields[2], 10, 64)
		if err != nil {
			continue
		}
		sizes[fields[3]] = blocks * kib
	}
	return sizes
}

// diskCandidates 找出已发现但未挂载的块设备。
//
// 过滤规则（按顺序）：① 必须出现在 /proc/mounts 的设备列之外（含 /dev/disk/by-uuid
// 等软链口径的比对用 basename）；② 跳过整盘（只列分区，避免把 /dev/sda 当可挂载目标）；
// ③ 跳过 swap 设备。返回按设备名排序的稳定列表。
func diskCandidates(root string, mounts []DiskUsage, swapPaths []string) []DiskCandidate {
	partitions := parsePartitions(readTrim(root + "proc/partitions"))
	mounted := make(map[string]struct{}, len(mounts))
	for _, mount := range mounts {
		mounted[path.Base(mount.Device)] = struct{}{}
	}
	swaps := make(map[string]struct{}, len(swapPaths))
	for _, swapPath := range swapPaths {
		swaps[path.Base(swapPath)] = struct{}{}
	}

	names := make([]string, 0, len(partitions))
	for name := range partitions {
		names = append(names, name)
	}
	sort.Strings(names)

	candidates := make([]DiskCandidate, 0, len(names))
	for _, name := range names {
		if isWholeDisk(name) {
			continue
		}
		if _, ok := mounted[name]; ok {
			continue
		}
		if _, ok := swaps[name]; ok {
			continue
		}
		candidates = append(candidates, DiskCandidate{
			Device:    "/dev/" + name,
			SizeBytes: partitions[name],
		})
	}
	return candidates
}

// isWholeDisk 判断设备名是整盘而非分区。
//
// 覆盖：sda/vda/xvda（无尾数字）vs sda1/vda1（有尾数字）；
// nvme0n1（整盘）vs nvme0n1p1（分区）；mmcblk0 vs mmcblk0p1；
// dm-0 / md0 这类虚拟设备按整盘处理（无 p 分隔符）。
func isWholeDisk(name string) bool {
	if name == "" {
		return true
	}
	// nvme / mmcblk / loop 族的分区带 "p" 分隔符。
	for _, prefix := range []string{"nvme", "mmcblk", "loop", "md", "dm-"} {
		if strings.HasPrefix(name, prefix) {
			if idx := strings.LastIndex(name, "p"); idx > 0 && idx < len(name)-1 {
				// 仅在 p 后全是数字时认为是分区。
				if isAllDigits(name[idx+1:]) {
					return false
				}
			}
			return true
		}
	}
	// sd / vd / xvd / hd 族：尾字符是数字即分区。
	last := name[len(name)-1]
	return !(last >= '0' && last <= '9')
}

// isAllDigits 报告 s 是否全为十进制数字且非空。
func isAllDigits(s string) bool {
	if s == "" {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// fileExists 是 os.Stat 的布尔包装（探测设备节点用）。
func fileExists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}
