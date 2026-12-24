# Contributing to JumpServer Agent CLI

[简体中文](CONTRIBUTING.zh-CN.md) · [README](README.md) · [Security](SECURITY.md)

For your first PR, pick one reproducible issue, run the CLI locally and add a test that demonstrates the fix. Documentation corrections and platform test reports are welcome too.

[Getting started](#start) · [Architecture](#architecture) · [Workflows](#flows) · [Testing](#tests) · [Issues and PRs](#pr) · [Maintenance](#maintenance) · [Releases](#release)

<a id="start"></a>
## Build your first checkout

Fork the repository on GitHub. Replace YOUR_ACCOUNT with your login. Use Git and Go 1.26.7 or later per [go.mod](go.mod). [CI](.github/workflows/ci.yml) uses Go 1.26.12. Use Node.js 22 for installer and integration tests, and GoReleaser v2 for release configuration checks.

```sh
git clone https://github.com/YOUR_ACCOUNT/jumpserver-agent-cli.git
cd jumpserver-agent-cli
git remote add upstream https://github.com/bovinphang/jumpserver-agent-cli.git
git switch -c fix/asset-sync
go mod download
go run ./cmd/jsa version
go run ./cmd/jsa --help
```

Expect `jsa dev` from the source build. To debug a local binary, run `go build -o build/jsa ./cmd/jsa` then `./build/jsa version`. In PowerShell use `go build -o build/jsa.exe ./cmd/jsa` and `.\build\jsa.exe version`. Calling the explicit path avoids picking up a global installation.

The current CLI is written in Go. npm distributes native binaries as version-matched optional dependencies. You can work on Go code without installing the npm package or connecting to JumpServer.

<a id="architecture"></a>
## Architecture and module ownership

```mermaid
flowchart LR
  Main[cmd/jsa] --> CLI[internal/cli]
  CLI --> Config[internal/config]
  CLI --> Agent[internal/integration]
  CLI -->|IPC| Daemon[internal/daemon]
  Daemon --> Config
  Daemon --> Inspect[internal/inspect]
  Daemon --> Remote[internal/remote]
  Remote --> API[JumpServer HTTPS API]
  Remote --> SSH[SSH gateway]
```

- [main.go](cmd/jsa/main.go) passes the interrupt context, version and streams to `cli.Run` and returns its exit code.
- [cli](internal/cli) defines Cobra commands, flags and output. Start with `root.go` for global behavior, `inventory.go` for assets and `operations.go` for sessions and tasks.
- [config](internal/config/config.go) loads YAML and resolves related files. [integration](internal/integration) manages skills and the MCP stdio server. Keep diagnostics off the protocol stream.
- [daemon](internal/daemon) handles IPC, request dispatch, prompts and task state. Compare `protocol.go` and `server.go` when changing a request. Transport uses a private Unix socket or a Windows named pipe.
- [inspect](internal/inspect/catalog.go) defines inspection commands. [remote](internal/remote) handles API access, asset discovery and SSH. Keep platform-specific agent code in the corresponding Unix and Windows files.

<a id="flows"></a>
## Trace a request

**Daemon lifecycle.** [daemon.Call](internal/daemon/protocol.go) first tries local IPC. If the connection fails, status and stop do not start a process. Other requests attempt to start the daemon and reconnect. When debugging, check `jsa daemon status` before assuming the running process uses your latest build.

**Configuration.** Trace `--config` from `cli/root.go` to `config.Load`. The default is `~/.jsa/config.yaml`. Related files such as `assets.yaml` live alongside it. Use a separate temporary directory for fixtures so tests cannot overwrite your inventory.

**Asset sync.** After an authorized API login, `jsa assets sync` sends a sync request through `app.call`. The daemon fetches assets, preserves API bindings by ID, creates missing bindings and retains non-API entries before saving. Test both a repeated sync and a mixed inventory.

**Sessions and tasks.** `jsa sessions list` queries live sessions. For a task, follow `daemon.Call` into [server.go](internal/daemon/server.go) and [state.go](internal/daemon/state.go). A session describes a connection. A task ID tracks an operation across verification and status checks.

```mermaid
flowchart TD
  A[CLI] --> B[daemon.Call]
  B --> C{Verification required?}
  C -->|Yes| D[Keep task ID]
  D --> E[Local verification]
  E --> F[tasks status]
  C -->|No| G[Result or error]
```

On exit code 7, retain the ID, complete the local prompt or run `jsa auth verify TASK_ID` in a trusted terminal, then `jsa tasks status TASK_ID`. Never retry a change automatically after a disconnect or unknown result.

<a id="tests"></a>
## Tests and troubleshooting

Run these checks from the repository root. `gofmt -l` should print nothing. Format only the Go files you changed with `gofmt -w`.

```sh
gofmt -l cmd internal tests
go vet ./...
go test ./cmd/... ./internal/...
goreleaser check
go test -v -count=1 ./tests/integration/...
npm test
```

The first four checks mirror [CI](.github/workflows/ci.yml). [Integration tests](.github/workflows/integration.yml) exercise local fixtures and packaging without a live JumpServer. `npm test` covers the installer only. Initial tool and dependency downloads may need network access.

- For a failing daemon test, run `go test -v -count=1 ./internal/daemon`. Narrow it with `-run TestName` and compare the request, result code and stored state. Use synthetic data.
- If Windows lists many untouched files, check `git ls-files --eol cmd internal tests`. Compare against an LF checkout before changing formatting.
- If an offline install fails, point `JSA_RELEASE_DIR` at the absolute directory containing all six archives and `checksums.txt`. Check the target OS and architecture. Never skip checksum verification.

<a id="pr"></a>
## Issues and pull requests

Search existing issues first. For a bug include the version or commit, OS, architecture, minimal sanitized steps, expected and actual results, and exit code. For a feature describe the use case, sample CLI behavior and compatibility impact. Report vulnerabilities privately per [SECURITY.md](SECURITY.md).

1. Keep each change focused. Use `feature/`, `fix/` or `refactor/` branches. Follow existing Go package boundaries, propagate context and handle errors explicitly. Add a regression test next to the affected package.
2. Review `git diff --staged` after staging only intended files. Run relevant checks before committing. Use Conventional Commits, e.g. `fix(daemon): preserve asset bindings during sync`.
3. Run `git push -u origin HEAD` and open a PR against the upstream default branch. Respond to review comments with changes or reasoning and rerun affected tests.

**PR checklist**

- [ ] Link the issue if available and explain the behavior before and after the change.
- [ ] List checks run, platforms covered and anything unverified.
- [ ] Update affected examples and both language versions. Remove secrets, real asset identifiers, verification URLs and local databases.

<a id="maintenance"></a>
## Maintenance checklist

- For CLI changes, compare help, JSON fields, exit codes and MCP behavior. For storage changes, test reading older fixtures and document backup and downgrade limits.
- Preserve the read-only default and per-change confirmation in confirm mode. Same-user processes share access to local IPC. Never log credentials or persist custom command text or output in the task database.
- For dependency upgrades review `go.mod` and `go.sum` together. Check [security automation](.github/workflows/security.yml) and rerun platform tests for changes to IPC, SSH agents or archive names.

<a id="release"></a>
## Releases for maintainers

Ordinary PRs do not require a tag. Review the [release guide](docs/release.md), [candidate workflow](.github/workflows/release.yml) and [publication workflow](.github/workflows/publish-v1.yml) together before any release.

1. **Prepare.** Check authorization, commit, tag, `package.json` version, both changelogs, CI and security results. In a clean checkout run `goreleaser check` and `goreleaser release --snapshot --skip=publish`. Snapshots are unsuitable for npm publication.
2. **Verify candidates.** Manual dispatch or a `v*` tag push starts the candidate workflow. Check [archive verification](scripts/verify-release.js), npm packaging and [installation smoke tests](scripts/smoke-release.js) on Linux, macOS and Windows for amd64 and arm64. Record missing native runs as unverified.
3. **Check the publication gate before pushing.** Only a push of `v1.0.3` currently invokes GitHub publication after smoke tests. Review version guards in both workflows for future releases. Stop if the tag moves or checksums differ. Disclose unsigned artifacts, verify draft attachments and download published files again to check them.
4. **Publish npm separately.** After GitHub verification and approval, publish and verify the six platform packages first, then publish the main package with `next` for beta/rc or `latest` for stable releases. On failure retry only the identical verified package. Do not rebuild or overwrite an existing version.
