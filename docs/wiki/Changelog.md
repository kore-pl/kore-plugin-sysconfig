# 变更记录

完整记录见 [CHANGELOG.md](../../CHANGELOG.md)。

## 0.1.0 — 2026-12-01

- 新增 8 个只读方法（概览 / 主机名 / 时区 / Swap / hosts / 内核参数 / 磁盘 / 能力矩阵）。
- 新增 8 个写方法：参数校验完整，执行受宿主协议层限制返回 `E_UNSUPPORTED`。
- 新增边界 / 故障 / e2e 测试；`depth_level` 如实声明 `basic`。
