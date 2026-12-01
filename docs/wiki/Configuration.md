# 配置

本插件不读配置文件，运行期只依赖内核注入的环境变量：

| 变量 | 用途 |
| --- | --- |
| `KORE_PLUGIN_SOCK` | 内核注入的 UDS 路径（必填，缺失即启动失败） |
| `KORE_PLUGIN_ID` / `KORE_PLUGIN_TOKEN` | 插件身份与握手凭据 |
| `KORE_STATE_DIR` | 插件数据目录；swap 文件只允许落在此目录下 |
| `KORE_LOG_LEVEL` | `debug` / `info` / `warn`（默认）/ `error`，日志写 stderr |
