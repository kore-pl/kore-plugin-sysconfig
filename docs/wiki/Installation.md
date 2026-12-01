# 安装

从 kore 软件商店安装 `sysconfig`，或手动解包：

```bash
tar -xzf sysconfig-0.1.1.tar.gz -C <plugins>/sysconfig/0.1.1/
```

`info.json` 声明的资源：内存 6 MB、CPU 配额 10%、进程数上限 16。`lifecycle: lazy`，
空闲 60 秒后由内核回收。唯一依赖是 kore 内核（`requires_kore: >=0.1.0 <0.2.0`）。
