# 变更记录

完整记录见 [CHANGELOG.md](../../CHANGELOG.md)。

## 0.1.1 — 2026-12-02

写通道闸门精确化（**没有解除任何写能力**）：

- 新增「受控 Tail」探测。ADR-0073 的 7 个命令形状全部 `Tail=0`（禁止追加参数），
  而内核执行路径是 `append(声明 argv, 请求 args...)` —— 主机名/时区/挂载点这类
  用户值无处可放，所以写方法继续返回 `E_UNSUPPORTED`，只是理由更精确。
- 删除两个虚构的 `file_write` 类名 `hosts.file` / `swap.fstab.d`（内核从未收录，
  且只能填 `/etc/`，等于放开任意 `/etc/*.conf`）。实际引用的类别只剩内核已落地的
  `sysctl.conf.d`。hosts / fstab 改为披露「待内核扩 filewrite 文件模型」。
- 拒绝原因逐条指向 ADR-0073 的具体补齐路径。

## 0.1.0 — 2026-12-01

- 新增 8 个只读方法（概览 / 主机名 / 时区 / Swap / hosts / 内核参数 / 磁盘 / 能力矩阵）。
- 新增 8 个写方法：参数校验完整，执行受宿主协议层限制返回 `E_UNSUPPORTED`。
- 新增边界 / 故障 / e2e 测试；`depth_level` 如实声明 `basic`。
