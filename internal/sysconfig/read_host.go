package sysconfig

import (
	"bufio"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"
)

// 本文件读主机身份：全部来自只读伪文件（/proc/sys/kernel/*、/etc/os-release），
// 不调用任何外部命令——读取能力不依赖 root、不依赖 systemd、不产生子进程。

// readTrim 读取单行文件并去空白；失败返回空串（读取失败一律降级为空，不报错中断整页）。
func readTrim(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return strings.TrimSpace(string(data))
}

// parseOSRelease 解析 /etc/os-release 的 KEY="value" 行，返回 name / id / version。
//
// 只取三个字段：PRETTY_NAME 优先，缺省回退 NAME；值两端引号剥除。
func parseOSRelease(content string) (name, id, version string) {
	values := make(map[string]string, 8)
	scanner := bufio.NewScanner(strings.NewReader(content))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		value = strings.TrimSpace(value)
		value = strings.Trim(value, `"'`)
		values[key] = value
	}
	name = values["PRETTY_NAME"]
	if name == "" {
		name = values["NAME"]
	}
	return name, values["ID"], values["VERSION_ID"]
}

// hostInfo 采集主机身份段；root 为 /（测试注入临时根）。
func hostInfo(root string) HostInfo {
	hostname := readTrim(root + "proc/sys/kernel/hostname")
	kernel := readTrim(root + "proc/sys/kernel/osrelease")
	osName, osID, osVersion := parseOSRelease(readTrim(root + "etc/os-release"))
	uptimeS := parseUptimeSeconds(readTrim(root + "proc/uptime"))

	info := HostInfo{
		Hostname:  hostname,
		OSName:    osName,
		OSID:      osID,
		OSVersion: osVersion,
		Kernel:    kernel,
		Arch:      runtime.GOARCH,
		UptimeS:   uptimeS,
	}
	if info.Arch == "amd64" {
		info.Arch = "x86_64"
	} else if info.Arch == "arm64" {
		info.Arch = "aarch64"
	}
	if uptimeS > 0 {
		boot := time.Now().Add(-time.Duration(uptimeS) * time.Second)
		info.BootTime = boot.Format(time.RFC3339)
	}
	return info
}

// parseUptimeSeconds 解析 /proc/uptime 首字段（"12345.67 98765.43"）。
func parseUptimeSeconds(content string) int64 {
	fields := strings.Fields(content)
	if len(fields) == 0 {
		return 0
	}
	seconds, err := strconv.ParseFloat(fields[0], 64)
	if err != nil || seconds < 0 {
		return 0
	}
	return int64(seconds)
}
