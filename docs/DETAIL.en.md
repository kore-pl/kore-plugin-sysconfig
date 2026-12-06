# System Settings Plugin (sysconfig)

> Version 0.3.0 · depth level **production** · `lifecycle: lazy` · `protocol: kore.plugin.v1`

## What it does

Fills the panel's most basic "manage the server" gap: hostname, timezone, swap, `/etc/hosts`,
kernel parameters and disk mounts — and states honestly which parts can be changed today.

## Capability status

| Layer | Methods | Status |
| --- | --- | --- |
| Read-only | `overview` `hostname.get` `timezone.get` `swap.get` `hosts.get` `sysctl.get` `disk.list` `capabilities` | **Fully working** — reads `/proc` and `/etc`; no root, no external commands, no subprocesses |
| Write | `hostname.set` `timezone.set` `swap.set` `hosts.set` `sysctl.set` `sysctl.persist` `disk.mount` `disk.umount` | **Working since 0.2.0** — executes via root-action (or direct root) with controlled tails, then reads back `/proc/sys`, timezone, `/proc/swaps`, mountinfo; a mismatch returns `E_UPSTREAM` |

## How writes are authorized

ADR-0018 forbids plugins from obtaining root. Root-needing actions must be declared as `root_actions`
and proxied by the kernel under **controlled command shapes** (ADR-0022); host file writes must go
through **controlled file-write classes** (ADR-0028). Both tables live in `pkg/pluginapi/` and cannot
be extended by a plugin.

The commands this plugin needs (`hostnamectl`, `timedatectl`, `sysctl`, `mount`, `umount`, `swapon`)
and the file classes (`/etc/hosts`, `/etc/sysctl.d/`, `/etc/fstab`) were added to those tables by
**ADR-0073**: each write verb now has a "fixed head + controlled tail" shape so user values can be
passed legitimately, while protected targets (all of `kernel.*`, critical mount points, swap files
outside the plugin data root) are still rejected at the **shape layer**.

Since `pkg/pluginapi` v0.5.0 shipped those shapes, this plugin declares 10 `root_actions` and its
`go.mod` requires `v0.6.0`. `sysconfig.capabilities` still decides **at runtime**: `writable=true`
only when the shape exists, the plugin is wired, and root/root-action channel is available —
otherwise it names the exact missing layer.

The gate remains a **runtime self-check**, so a host without systemd or without the root-action
channel degrades honestly to `E_UNSUPPORTED` / `E_NEED_ROOT` instead of pretending.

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
