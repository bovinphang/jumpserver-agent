# jsa 分发与发布

npm 安装命令为 `npm install -g @bovinphang/jumpserver-agent-cli`。暂不要求代码签名及公证，系统可能提示警告。必须校验 SHA-256。

## 安装与升级

在可信的仓库检出目录中运行脚本。省略版本时选择 GitHub 最新稳定版，指定版本可带 v。脚本依赖 curl 和 tar，Windows 使用系统自带的 curl.exe、tar.exe，Linux 和 macOS 还需要 sha256sum 或 shasum。

```sh
sh scripts/install.sh v1.0.2
```

```powershell
pwsh -File scripts/install.ps1 -Version v1.0.2
```

默认写入 ~/.local/bin 或 %LOCALAPPDATA%\Programs\jsa，可通过 JSA_INSTALL_DIR 指定其他目录。将提示的目录加入 PATH 后运行 `jsa version` 和 `jsa doctor`。设置 JSA_RELEASE_DIR 为可信离线目录绝对路径时，脚本从该目录读取 checksums.txt 和归档。离线清单必须独立确认来源，脚本按清单选择版本，含预发布版本的目录请显式指定版本。

直接部署时从同一版本获取 checksums.txt 和对应 jsa-版本-系统-架构 归档。系统为 windows、darwin、linux，架构为 amd64 或 arm64。用 Get-FileHash、sha256sum 或 shasum -a 256 核对 SHA-256，在新目录解压 zip 或 tar.gz。确认 version 输出后再替换旧程序。

从 1.0.2 起，npm 需要 Node.js 20+ 和可选依赖。离线试装时在空项目中同时指定主包和当前平台包，例如 Windows x64 使用 `npm install --offline --ignore-scripts --no-audit ./bovinphang-jumpserver-agent-cli-1.0.2.tgz ./bovinphang-jumpserver-agent-cli-win32-x64-1.0.2.tgz`。升级沿用原渠道，安装器仅替换二进制文件。npm 升级建议先在临时项目验证，包管理器自身的全局卸载和回滚行为不受安装器控制。降级前备份配置并检查数据格式兼容性。

## 候选验证

在干净检出中运行 `goreleaser check` 和 `goreleaser release --snapshot --skip=publish` 检查构建。快照版本不能直接用于 npm。完整演练从已核对提交的版本标签手动启动 Release candidate，标签必须匹配 package.json 的 version 字段和六个 optionalDependencies 的精确版本。

```sh
goreleaser release --skip=publish
node scripts/verify-release.js dist v1.0.2
node scripts/pack-release.js dist
node scripts/smoke-release.js dist
```

verify-release 逐个核对六个归档并生成 checksums.txt，仅在临时工作区生成。smoke-release 在当前平台试装三种渠道。六台原生 runner 均须通过，缺少对应架构时保留未验证状态。运行 `go test ./tests/integration -count=1 -v` 可离线检查测试归档、异常回退和平台映射。

## 正式发布前的人工门槛

1. 获得单独授权，确认 npm 包名、权限、标签、提交和版本未被占用。标签移动立即停止。确认 CI、集成测试、安全检查和变更记录。
2. 暂不强制代码签名和公证，发布说明需披露未签名。重新归档并重新生成最终清单，重新生成 npm 包，核对公开发布配置。
3. 创建 GitHub 草稿，下载附件逐一核对最终清单，复测六平台及升级路径，保存提交、签名状态、附件和 npm tgz 摘要。附件不符立即停止。
4. 再次核实远程标签和提交后先发布 GitHub Release，重新下载核验后再发布 npm。beta、rc 使用 next，稳定版使用 latest。若 npm 失败，仅重试已核验的同一 tgz，核对其摘要及内置清单，不重建或覆盖已发布版本。

### npm 发布顺序

仅在完成上述人工核验并获准发布后执行。确认 dist 只含本次验证过的产物。先发布六个平台包并逐个核对 registry 返回的完整性摘要，全部一致后再发布主包。若中断，已发布的平台包只做摘要核验。以下为稳定版示例。

```bash
set -eu
v=$(node -p "require('./package.json').version")
for os in linux darwin win32; do
  for cpu in x64 arm64; do
    pkg="bovinphang-jumpserver-agent-cli-$os-$cpu"
    file="dist/$pkg-$v.tgz"
    npm publish "./$file" --access public --tag latest
    test "$(npm view "@bovinphang/jumpserver-agent-cli-$os-$cpu@$v" dist.integrity --registry=https://registry.npmjs.org/)" = "sha512-$(openssl dgst -sha512 -binary "$file" | openssl base64 -A)"
  done
done
npm publish "./dist/bovinphang-jumpserver-agent-cli-$v.tgz" --access public --tag latest
```
