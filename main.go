// Package main 是 kore 的 sysconfig 插件：系统设置集中管理。
//
// 能力面分两层，诚实标注：
//   - **只读（全部真实可用）**：sysinfo 概览、主机名、时区与 NTP、Swap 用量、
//     /etc/hosts 条目、内核参数、挂载清单与未挂载设备候选。
//   - **写入（依赖宿主受控通道）**：主机名 / 时区 / Swap / hosts / sysctl / 挂载。
//     ADR-0018 规定插件永不获得 root，写操作只能经内核的 root_actions（受控命令
//     形状，ADR-0022）或 file_write（受控文件类别，ADR-0028）。本插件需要的
//     hostnamectl / timedatectl / sysctl / mount / umount / swapon 形状，以及
//     /etc/hosts、/etc/sysctl.d、fstab 的 file_write 类别，宿主协议层**当前都没有**
//     （结论由 pkg/pluginapi.ValidateRootAction 实测，见 internal/sysconfig/gate.go）。
//     因此写方法一律返回 E_UNSUPPORTED + 可读下一步，**绝不伪成功**（ADR-0023 G-31）。
//
// 协议面（kore.plugin.v1）：连接内核注入的 UDS → kore.hello 握手 → 会话循环读
// request、按 method 分发并回 response；stdout 留给协议，日志一律写 stderr。
package main

import (
	"fmt"
	"log/slog"
	"net"
	"os"

	"github.com/pengtang1024/kore-plugin-sysconfig/internal/sysconfig"
)

// main 按退出码区分失败：0 优雅退出、1 启动或协议失败。
func main() {
	logger := newLogger(os.Getenv("KORE_LOG_LEVEL"))
	if err := run(logger); err != nil {
		logger.Error("插件退出", "err", err)
		os.Exit(1)
	}
}

// run 依次完成配置、建连、握手与会话循环；收到 kore.shutdown 后返回 nil。
func run(logger *slog.Logger) error {
	cfg, err := loadConfig()
	if err != nil {
		return err
	}
	rt := sysconfig.NewRuntime(sysconfig.Options{
		Root:       "/",
		StateDir:   cfg.stateDir,
		PluginID:   cfg.id,
		Version:    cfg.version,
		RootAction: rootActionFunc(),
	})
	conn, err := net.Dial("unix", cfg.socket)
	if err != nil {
		return fmt.Errorf("连接主壳 socket %s: %w", cfg.socket, err)
	}
	defer func() { _ = conn.Close() }()
	if err := handshake(conn, cfg); err != nil {
		return err
	}
	logger.Info("hello 完成", "plugin_id", cfg.id, "version", cfg.version,
		"root", sysconfig.IsRoot(), "write_blockers", len(sysconfig.ShapeBlockers()))
	return serve(conn, cfg, rt, logger)
}
