# JumpServer Agent CLI

[简体中文与安装步骤](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/README.zh-CN.md) · [Security](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/SECURITY.md) · [Release candidate](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/docs/release.md)

An independent community CLI for authorized Linux assets behind JumpServer. Version 1.0.1 uses SHA-256 checksums without code signing. The Python command and configuration formats are not supported.

## Quick start

Node.js 20+ · curl · tar

```sh
npm install -g @bovinphang/jumpserver-agent-cli
jsa version
jsa doctor
```

Choose the Windows, Linux or macOS archive for amd64 or arm64. Verify its checksum against a trusted manifest, extract it and add its directory to PATH. Run `.\jsa.exe version` on Windows or `./jsa version` on Unix from the extracted directory. No Go or Python runtime is required.

For an offline candidate set, point `JSA_RELEASE_DIR` to the absolute directory containing all six archives and checksums.txt. Run `pwsh -File scripts/install.ps1 -Version 1.0.1` or `sh scripts/install.sh 1.0.1` from this checkout. With Node 20+, the same directory can back `npm install -g ./dist/bovinphang-jumpserver-agent-cli-1.0.1.tgz`.

Obtain verified OpenSSH host keys from your administrator. Supply a known_hosts file during setup. Load your SSH key into the local ssh-agent if using public key authentication. The wizard accepts manual registration, a restricted SSH command, version 1 YAML or authorized asset discovery over HTTPS.

```sh
jsa init
jsa doctor
jsa assets list
jsa inspect disk production-01
jsa inspect all production-01 --service nginx.service --json
```

Replace the example ID with a listed asset. API users can run `jsa auth login` and `jsa assets sync`. For exit code 7 keep the task ID, complete the local prompt or run `jsa auth verify TASK_ID` in a trusted terminal, then check `jsa tasks status TASK_ID`. Never resubmit an operation with an unknown outcome.

New assets are read-only. Only change privileges in a trusted terminal. Agents running under your OS account share that account’s capabilities. Do not put secrets into commands or scripts. The gateway must support SSH exec with a fixed IP and Linux account. Interactive menus are unsupported.

## Agent setup

Run `jsa skills install --client codex` and `jsa mcp install --client codex` to preview changes. Repeat with `--apply` after checking the paths. Other adapters are claude, cursor and openclaw. For manual MCP setup use `jsa mcp serve` over stdio. Do not load the legacy Python skill.

Build with `go build ./cmd/jsa`. Run `go vet ./...` and `go test ./...`. See the [validation notes](https://github.com/bovinphang/jumpserver-agent-cli/blob/main/docs/validation/jumpserver-v3.md) before deploying against a real instance.
