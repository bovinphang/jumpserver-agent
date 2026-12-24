const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const assert = require('node:assert/strict')
const { execFileSync, execSync } = require('node:child_process')
const { version } = require('../package.json')
const { asset, digest } = require('./install')
const { verify } = require('./verify-release')

function smoke(dir) {
  verify(dir, version)
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'jsa smoke '))
  const win = process.platform === 'win32'
  const bin = win ? 'jsa.exe' : 'jsa'
  const env = { ...process.env, JSA_RELEASE_DIR: dir, JSA_INSTALL_DIR: path.join(tmp, 'local bin') }
  const opt = { env, cwd: tmp, encoding: 'utf8', stdio: 'pipe' }
  function check(command, args = []) {
    assert.equal(execFileSync(command, [...args, 'version'], opt).trim(), 'jsa ' + version)
  }
  try {
    fs.copyFileSync(path.join(dir, asset(version)), path.join(tmp, asset(version)))
    execFileSync('tar', ['-xf', asset(version), bin], opt)
    check(path.join(tmp, bin))
    const script = path.join(__dirname, win ? 'install.ps1' : 'install.sh')
    execFileSync(win ? 'pwsh' : 'sh', win ? ['-NoProfile', '-File', script, version] : [script, version], opt)
    check(path.join(env.JSA_INSTALL_DIR, bin))
    fs.copyFileSync(path.join(dir, 'bovinphang-jumpserver-agent-cli-' + version + '.tgz'), path.join(tmp, 'jsa.tgz'))
    const contents = execFileSync('tar', ['-tzf', 'jsa.tgz'], opt).trim().split(/\r?\n/)
    const files = ['package.json', 'README.md', 'README.zh-CN.md', 'LICENSE', 'CHANGELOG.md',
      'scripts/run.js', 'checksums.txt']
    assert.deepEqual(contents.sort(), files.map(file => 'package/' + file).sort())
    const readme = execFileSync('tar', ['-xOf', 'jsa.tgz', 'package/README.md'], opt)
    assert.ok(readme.includes('npm install -g @bovinphang/jumpserver-agent-cli'))
    fs.writeFileSync(path.join(tmp, 'package.json'), '{}')
    const platform = 'bovinphang-jumpserver-agent-cli-' + process.platform + '-' + process.arch + '-' + version + '.tgz'
    fs.copyFileSync(path.join(dir, platform), path.join(tmp, 'platform.tgz'))
    execSync('npm install --offline --ignore-scripts --include=optional --no-fund --no-audit ./jsa.tgz ./platform.tgz', opt)
    const runner = 'node_modules/@bovinphang/jumpserver-agent-cli/scripts/run.js'
    check(process.execPath, [runner])
    const installed = path.join(tmp, 'node_modules/@bovinphang/jumpserver-agent-cli-' + process.platform + '-' + process.arch)
    assert.equal(digest(path.join(installed, bin)), digest(path.join(tmp, bin)))
    fs.renameSync(installed, installed + '-missing')
    assert.throws(() => check(process.execPath, [runner]), error => error.stderr.includes('--include=optional'))
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true })
  }
}
if (require.main === module) smoke(path.resolve(process.argv[2]))
module.exports = smoke
