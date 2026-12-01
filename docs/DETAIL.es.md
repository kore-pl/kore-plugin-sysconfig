# System Settings Plugin (sysconfig)

> Version 0.1.0 · depth level **basic** · `lifecycle: lazy` · `protocol: kore.plugin.v1`

## What it does

Fills the panel's most basic "manage the server" gap: hostname, timezone, swap, `/etc/hosts`,
kernel parameters and disk mounts — and states honestly which parts can be changed today.

## Capability status

| Layer | Methods | Status |
| --- | --- | --- |
| Read-only | `overview` `hostname.get` `timezone.get` `swap.get` `hosts.get` `sysctl.get` `disk.list` `capabilities` | **Fully working** — reads `/proc` and `/etc`; no root, no external commands, no subprocesses |
| Write | `hostname.set` `timezone.set` `swap.set` `hosts.set` `sysctl.set` `sysctl.persist` `disk.mount` `disk.umount` | **Input validation complete; execution blocked** — returns `E_UNSUPPORTED` with an actionable next step, **never fakes success** |

## Why writes are blocked

ADR-0018 forbids plugins from obtaining root. Root-needing actions must be declared as `root_actions`
and proxied by the kernel under **controlled command shapes** (ADR-0022); host file writes must go
through **controlled file-write classes** (ADR-0028). Both tables live in `pkg/pluginapi/` and cannot
be extended by a plugin.

The commands this plugin needs (`hostnamectl`, `timedatectl`, `sysctl`, `mount`, `umount`, `swapon`)
and the file classes (`/etc/hosts`, `/etc/sysctl.d/`, `/etc/fstab`) are **not in those tables** —
verified empirically with `pluginapi.ValidateRootAction`, not inferred from docs.

Declaring them anyway would make the plugin **uninstallable** (kernel schema validation rejects it),
so the plugin declares nothing and returns `E_UNSUPPORTED` instead. `sysconfig.capabilities` lists
every missing piece, the file to fix, and how it activates.

The gate is a **runtime self-check**: once the kernel adds a shape or class, the corresponding method
is released automatically — no logic change in this plugin.

## Security

- **Dangerous parameters rejected**: the `sysctl` allowlist contains no `kernel.*` key at all
  (`kernel.core_pattern` is a classic privilege-escalation vector), nor `vm.overcommit_memory`
  or `net.ipv4.ip_forward`.
- **Zero intrusion**: swap files may only live under the plugin data root (`KORE_STATE_DIR/swap`).
- **No system teardown**: `disk.umount` refuses `/`, `/usr`, `/var`, `/etc`, `/boot`, `/home`, `/tmp`
  and any of their **ancestors**.
- **No fake success**: `TestWriteMethodsNeverSucceed` asserts across all write methods that even
  valid input must not succeed while execution is unimplemented.

## Tests

```
internal/sysconfig/   parsers / validators / gate / methods (fixture-driven unit tests)
tests/boundary/       concurrency (-race target) / malformed input / injection / oversized payloads
tests/fault/          four classes: kill -9 / timeout / disk full / cgroup pressure
tests/e2e/            real /proc read-only checks + "writes stay blocked even on the real host"
```

See [DETAIL.md](DETAIL.md) (Simplified Chinese) for the full design and remediation path.
