const test = require('node:test')
const assert = require('node:assert/strict')
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const { execFileSync, execSync } = require('node:child_process')
const { createHash } = require('node:crypto')
const { asset, install } = require('./install')
const { verify, channel } = require('./verify-release')
const { version } = require('../package.json')

test('matrix', () => {
  const names = new Set()
  for (const platform of ['win32', 'linux', 'darwin']) {
    for (const arch of ['arm64', 'x64']) names.add(asset(version, platform, arch))
  }
  assert.equal(names.size, 6)
  assert.ok(names.has('jsa-' + version + '-windows-amd64.zip'))
  assert.throws(() => asset(version, 'linux', 'ia32'))
  assert.throws(() => asset(version, 'freebsd', 'arm64'))
})

test('release', () => {
  assert.equal(channel('v1.0.0'), 'latest')
  assert.equal(channel('v1.0.0-beta.1'), 'next')
  assert.equal(channel('v1.0.0-rc.1'), 'next')
  assert.throws(() => channel('v1.0.0-nightly'))
  assert.throws(() => verify(path.join(__dirname, 'absent'), version), /checksums/)
})

test('install', t => {
  const tmp = fs.mkdtempSync(path.join(os.tmpdir(), 'jsa test '))
  t.after(() => fs.rmSync(tmp, { recursive: true, force: true }))
  const dir = path.join(tmp, 'local bin')
  const win = process.platform === 'win32'
  const bin = win ? 'jsa.exe' : 'jsa'
  const name = asset(version)
  const archive = path.join(tmp, name)
  const sums = path.join(tmp, 'checksums.txt')
  function build(v) {
    fs.writeFileSync(path.join(tmp, 'main.go'), 'package main\nimport "fmt"\nfunc main(){fmt.Println("jsa ' + v + '")}')
    execFileSync('go', ['build', '-o', bin, 'main.go'], { cwd: tmp })
    execFileSync('tar', [win ? '-acf' : '-czf', name, bin], { cwd: tmp })
    const hash = createHash('sha256').update(fs.readFileSync(archive)).digest('hex')
    fs.writeFileSync(sums, hash + '  ' + name + '\n')
  }
  const script = path.resolve(__dirname, './install.' + (win ? 'ps1' : 'sh'))
  const dest = path.join(dir, bin)
  const env = { ...process.env, JSA_RELEASE_DIR: tmp, JSA_INSTALL_DIR: dir }
  function runScript(v) {
    execFileSync(win ? 'pwsh' : 'sh', win ? ['-NoProfile', '-File', script, v] : [script, v],
      { env, stdio: 'pipe' })
  }
  build(version)
  const pkg = path.join(tmp, 'pkg')
  fs.mkdirSync(path.join(pkg, 'scripts'), { recursive: true })
  for (const file of ['scripts/install.js', 'scripts/run.js', 'package.json', 'README.md', 'README.zh-CN.md', 'CHANGELOG.md', 'LICENSE']) {
    fs.copyFileSync(path.join(__dirname, '..', file), path.join(pkg, file))
  }
  const rows = []
  for (const platform of ['linux', 'darwin', 'win32']) {
    for (const arch of ['x64', 'arm64']) {
      const file = asset(version, platform, arch)
      if (file !== name) fs.writeFileSync(path.join(tmp, file), 'fixture')
      rows.push(require('./install').digest(path.join(tmp, file)) + '  ' + file)
    }
  }
  fs.writeFileSync(sums, rows.join('\n'))
  fs.copyFileSync(sums, path.join(pkg, 'checksums.txt'))
  execSync('npm pack --offline ./pkg', { cwd: tmp, stdio: 'pipe' })
  require('./smoke-release')(tmp)
  runScript('latest')
  const saved = fs.readFileSync(dest)
  runScript('v' + version)
  install(dir, sums, tmp)
  fs.appendFileSync(archive, 'broken')
  assert.throws(() => runScript(version))
  assert.throws(() => install(dir, sums, tmp), /SHA-256/)
  assert.deepEqual(fs.readFileSync(dest), saved)
  build('0.0.0')
  assert.throws(() => runScript(version))
  assert.throws(() => install(dir, sums, tmp), /version/)
  assert.deepEqual(fs.readFileSync(dest), saved)
  fs.unlinkSync(archive)
  assert.throws(() => runScript(version))
  assert.throws(() => install(dir, sums, tmp))
  assert.deepEqual(fs.readFileSync(dest), saved)
})
