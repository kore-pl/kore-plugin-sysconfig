package sysconfig

import (
	"strconv"
	"strings"
)

// 本文件是写方法的**参数校验**（不含 IP 之外的业务判断），单独成文件便于测试
// 逐条覆盖反例：校验是写操作唯一的安全前置，必须能单独验证。

// itoa 是 strconv.Itoa 的短别名（本包多处用于拼错误文案）。
func itoa(value int) string { return strconv.Itoa(value) }

// validateSwapSize 校验 swap 文件大小（MB）；上限 2 GiB。
func validateSwapSize(sizeMB int64) string {
	if sizeMB <= 0 {
		return "swap 大小必须是正整数（单位 MB），如 2048"
	}
	const maxMB = int64(swapFileLimit >> 20)
	if sizeMB > maxMB {
		return "swap 文件最大 " + itoa(int(maxMB)) + " MB（2 GiB），当前请求 " + strconv.FormatInt(sizeMB, 10) + " MB"
	}
	if sizeMB < 64 {
		return "swap 文件最小 64 MB，太小的 swap 没有实际意义"
	}
	return ""
}

// validateSwapPath 校验 swap 文件路径：必须在插件数据根内（零侵入）。
//
// 只允许落在 <dataRoot>/ 下：swap 文件写宿主任意路径等于绕过零侵入。
// 路径必须绝对或相对于数据根，且不得含 .. —— 越界一律拒。
func validateSwapPath(path, dataRoot string) string {
	if path == "" {
		return "swap 文件路径不能为空"
	}
	if strings.Contains(path, "..") {
		return "swap 文件路径不能包含 .."
	}
	if !strings.HasPrefix(path, "/") {
		path = dataRoot + "/" + path
	}
	cleanRoot := strings.TrimSuffix(dataRoot, "/") + "/"
	if !strings.HasPrefix(path, cleanRoot) {
		return "swap 文件必须放在插件数据目录 " + cleanRoot + " 内（安装目录外不写，ADR-0023 零侵入）"
	}
	if strings.HasSuffix(path, "/") {
		return "swap 文件路径必须是文件而不是目录"
	}
	return ""
}

// deviceSubDirs 是允许的 /dev 子目录：LVM / dm 与按 UUID/标签寻址的设备
// 在真实系统里都以两级形式出现（/dev/mapper/vg-lv、/dev/disk/by-uuid/<uuid>），
// 把它们当成"多级路径"拒掉会让挂载功能对 LVM 用户完全不可用。
var deviceSubDirs = map[string]struct{}{
	"mapper": {}, "disk": {}, "dm": {}, "md": {}, "vg": {},
}

// validateDevicePath 校验块设备路径。
//
// 允许两种形状：
//   - /dev/<name>（单层，如 /dev/sdb1、/dev/nvme0n1p1）
//   - /dev/<subdir>/<name>（两级，subdir ∈ deviceSubDirs，如 /dev/mapper/vg-lv）
//
// 拒绝：非 /dev 前缀、空名、超过两级的深路径、含 .. 或控制字符。
func validateDevicePath(device string) string {
	if device == "" {
		return "设备不能为空，请从磁盘列表中选择"
	}
	if !strings.HasPrefix(device, "/dev/") {
		return "设备路径必须以 /dev/ 开头，如 /dev/sdb1"
	}
	if strings.ContainsAny(device, "\\\n\r\t\x00") {
		return "设备路径不能含反斜杠或控制字符"
	}
	if strings.Contains(device, "..") {
		return "设备名不能包含 .."
	}
	segments := strings.Split(strings.TrimPrefix(device, "/dev/"), "/")
	for _, segment := range segments {
		if segment == "" {
			return "设备路径不能有空段（如重复的 /）"
		}
	}
	if len(segments) == 1 {
		return ""
	}
	if len(segments) == 2 {
		if _, ok := deviceSubDirs[segments[0]]; !ok {
			return "不支持 /dev/" + segments[0] + "/… 形式；只有 mapper / disk / dm / md / vg 子目录允许两级路径"
		}
		return ""
	}
	return "设备路径层级过深，最多支持 /dev/<子目录>/<设备名>"
}

// validateMountPoint 校验挂载点：绝对路径、无 ..、非根、长度受限。
func validateMountPoint(mountPoint string) string {
	if mountPoint == "" {
		return "挂载点不能为空，如 /mnt/data"
	}
	if !strings.HasPrefix(mountPoint, "/") {
		return "挂载点必须是绝对路径，如 /mnt/data"
	}
	if mountPoint == "/" {
		return "不能把设备挂到根 / 上（会覆盖系统）"
	}
	if strings.Contains(mountPoint, "..") {
		return "挂载点不能包含 .."
	}
	if strings.ContainsAny(mountPoint, "\n\r\t\x00") {
		return "挂载点不能含控制字符"
	}
	if len(mountPoint) > 200 {
		return "挂载点路径过长（上限 200 字符）"
	}
	return ""
}

// criticalMounts 是**禁止卸载**的挂载点：卸了会直接让系统失去可用性。
var criticalMounts = []string{
	"/", "/boot", "/boot/efi", "/usr", "/var", "/etc", "/home", "/root",
	"/proc", "/sys", "/dev", "/run", "/tmp", "/opt",
}

// validateNotCriticalMount 拒绝卸载关键挂载点或它们的父级。
//
// 判据：目标等于关键点，或是某关键点的祖先（卸载 /usr 的父级同样致命）。
func validateNotCriticalMount(mountPoint string) string {
	cleaned := strings.TrimSuffix(mountPoint, "/")
	if cleaned == "" {
		cleaned = "/"
	}
	for _, critical := range criticalMounts {
		if cleaned == critical {
			return "不能卸载关键挂载点 " + critical + "（会让系统立即不可用）"
		}
		if critical != "/" && strings.HasPrefix(critical, cleaned+"/") {
			return "不能卸载 " + cleaned + "：它是关键挂载点 " + critical + " 的上级"
		}
	}
	return ""
}
