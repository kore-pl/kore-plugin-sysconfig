//go:build !linux

package sysconfig

// isLinuxRuntime 报告当前平台是 Linux（非 linux 构建下恒假）。
func isLinuxRuntime() bool { return false }
