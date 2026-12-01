//go:build linux

package sysconfig

// isLinuxRuntime 报告当前平台是 Linux（在 linux 构建下恒真）。
func isLinuxRuntime() bool { return true }
