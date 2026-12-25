# Changelog

[简体中文](CHANGELOG.zh-CN.md)

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

## [1.2.0] - 2026-12-25

- Added `jsa ssh trust`, interactive SSH and HTTPS fingerprint verification, and gateway record checks in `doctor`.
- Accept bare asset UUIDs for single-account assets. Fixed account aliases, repeated inspection rate limits, argument validation, help and timeout handling.
- Binaries are unsigned and not notarized. Verify downloaded archives against `checksums.txt`.

## [1.1.0] - 2026-12-25

- Run `jsa update` to upgrade standalone binaries or global npm and pnpm installations. Use `--check --json` for a read-only version check.
- Sync managed skills independently for Codex, Claude, Cursor and OpenClaw. Switch layouts with `--skills-layout separate|suite`. Modified files are protected by default and backed up before forced replacement.
- Upgrade older versions through the original installation channel first. The release binaries are unsigned and not notarized. Verify standalone downloads against `checksums.txt`.

## [1.0.3] - 2026-12-24

- Install native binaries from platform-specific npm packages without a GitHub download.

## 1.0.1

- Include the repository README, MIT license and package metadata in npm releases.

## 1.0.0

Go-based jsa, six native builds and npm installation.

## 1.0.0-beta.1 (local candidate)

- New Go CLI, readonly inspections, user daemon, six embedded Skills and MCP stdio.
- Breaking change: initialize a new ~/.jsa directory. The old command syntax and Python inventory are unsupported.

## [0.1.0] - 2026-12-22

First public release.

### Added

- Register JumpServer machines on a Windows host and operate them through the CLI `jsa`, the [Skill](skills/jumpserver-agent/SKILL.md), or the MCP stdio server `jsa-mcp`.
- Authenticate with `ssh_key`, `route`, or `token`. Passwords are stored in Windows Credential Manager; SSH keys are signed through Windows ssh-agent. MFA and credential updates use local dialogs.
- Enforce per-machine access with `readonly`, `confirm` (default), or `full`. Built-in queries are `hostname` and `disk_usage`. Other commands, scripts, and `--sudo` follow the selected policy.
- Connect to multiple machines concurrently and reuse a session by `task_id`. Commands run sequentially per task and machine in a fresh Bash process.
- Record request identifiers so repeated submissions can be inspected with `status`. Results of `outcome_unknown` must be verified remotely before any retry.
- Verify the remote IP and optional Linux user before running work. Trust the JumpServer gateway through a known_hosts file.

### Security

- Keep inventory, credentials, and trusted host records in a private local directory. Do not write passwords into inventory JSON.
- Treat a task ID as a work-state separator, not an access-control boundary. Open the CLI and MCP only to trusted local agents under the same Windows user.
- Do not blindly retry after a disconnect, timeout, or `outcome_unknown` result.
