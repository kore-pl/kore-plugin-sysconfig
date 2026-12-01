# Changelog

All notable changes to this project are documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [0.1.0] - 2026-12-01

### Added

- **只读能力面（全部真实可用，8 个方法）**
  - `sysconfig.overview`：主机名 / OS / 内核 / 架构 / 运行时长 / CPU 型号与核数 / 内存与 Swap / 各分区用量 / 负载。
  - `sysconfig.hostname.get`：当前主机名与 FQDN 推断。
  - `sysconfig.timezone.get`：时区（软链推断）/ 本地时间 / UTC 偏移 / NTP 三态 / 30 个常用时区白名单。
  - `sysconfig.swap.get`：swap 设备与文件清单、swappiness、可创建上限、数据根。
  - `sysconfig.hosts.get`：`/etc/hosts` 解析为条目（行号 / IP / 主机名 / 注释 / 受控块标记）。
  - `sysconfig.sysctl.get`：14 项白名单参数当前值 + 只读观测项（`kernel.*` / `ip_forward` 等）。
  - `sysconfig.disk.list`：挂载清单（含只读标记与选项）+ 未挂载分区候选。
  - `sysconfig.capabilities`：能力矩阵 + 阻塞项与补齐路径。
- **写入能力面（参数校验完整，执行按 ADR-0023 / ADR-0018 受阻）**
  - 8 个写方法：`hostname.set` / `timezone.set` / `swap.set` / `hosts.set` /
    `sysctl.set` / `sysctl.persist` / `disk.mount` / `disk.umount`。
  - 三者顺序固定：参数校验（`E_INVALID`）→ 通道闸门（`E_UNSUPPORTED`）→ 执行（当前不可达）。
  - 闸门是**运行时自检**：用 `pluginapi.ValidateRootAction` 与 `FileWritePrefixClasses` 探测宿主协议层，
    内核补齐后自动放行，不需要改判定逻辑。
- **安全边界**：`sysctl` 白名单拒绝 `kernel.*` 整族；swap 文件限插件数据根内；
  `disk.umount` 拒关键挂载点及其上级；全部输入显式校验（IP / 主机名 / 时区 / 路径 / 控制字符）。

### Notes

- `depth_level` 如实声明 **basic**：写面受宿主协议层限制未实现，不冒充 production。
- 不声明 `root_actions`：宿主没有对应受控形状，声明会导致内核安装期校验拒绝（插件装不上）。
- 零侵入：不写安装目录外任何路径、不建用户 / unit、无常驻任务、无 ticker、无后台 goroutine。

### Tests

- `internal/sysconfig`：解析器 / 校验器 / 闸门 / 方法，fixture 驱动的单元测试（含畸形输入与注入尝试）。
- `tests/boundary`：并发（`-race` 目标）/ 畸形 params / 注入 / 超限载荷。
- `tests/fault`：四类故障注入（kill -9 / 超时 / 磁盘满 / cgroup 压力）。
- `tests/e2e`：真机 `/proc` 只读验证 + 「真机上写也全被拦」断言。
