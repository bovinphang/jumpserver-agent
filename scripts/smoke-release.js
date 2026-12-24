const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const assert = require('node:assert/strict')
const { execFileSync, execSync } = require('node:child_process')
const { version } = require('../package.json')
const { asset } = require('./install')
const { verify } = require('./verify-release')

function smoke(dir) {
  verify(dir, version)
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'jsa smoke '))
  const win = process.platform === 'win32'
  const bin = win ? 'jsa.exe' : 'jsa'
  const env = { ...process.env, JSA_RELEASE_DIR: dir, JSA_INSTALL_DIR: path.join(tmp, 'local bin') }
  const opt = { env, cwd: tmp, encoding: 'utf8' }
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
      'scripts/install.js', 'scripts/run.js', 'checksums.txt']
    assert.deepEqual(contents.sort(), files.map(file => 'package/' + file).sort())
    const readme = execFileSync('tar', ['-xOf', 'jsa.tgz', 'package/README.md'], opt)
    assert.ok(readme.includes('npm install -g @bovinphang/jumpserver-agent-cli'))
    fs.writeFileSync(path.join(tmp, 'package.json'), '{}')
    execSync('npm install --offline --no-fund --no-audit ./jsa.tgz', opt)
    check(process.execPath, ['node_modules/@bovinphang/jumpserver-agent-cli/scripts/run.js'])
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true })
  }
}
if (require.main === module) smoke(path.resolve(process.argv[2]))
module.exports = smoke
