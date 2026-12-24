const fs = require('node:fs')
const path = require('node:path')
const { execFileSync } = require('node:child_process')
const { createHash } = require('node:crypto')
const { version } = require('../package.json')

function asset(v, platform = process.platform, arch = process.arch) {
  if (!['linux', 'darwin', 'win32'].includes(platform) || !['arm64', 'x64'].includes(arch)) {
    throw new Error('不支持的平台 ' + platform + '/' + arch)
  }
  const win = platform === 'win32'
  return ['jsa', v, win ? 'windows' : platform, arch === 'x64' ? 'amd64' : arch].join('-') +
    (win ? '.zip' : '.tar.gz')
}

function digest(file) {
  return createHash('sha256').update(fs.readFileSync(file)).digest('hex')
}

function checksum(sums, name) {
  const rows = fs.readFileSync(sums, 'utf8').trim().split(/\r?\n/)
    .map(line => line.split(/\s+/)).filter(row => row[1] === name)
  if (rows.length !== 1 || rows[0].length !== 2 || !/^[a-f0-9]{64}$/.test(rows[0][0])) {
    throw new Error('SHA-256 清单异常 ' + name)
  }
  return rows[0][0]
}

function install(dir, sums, source) {
  const name = asset(version)
  const hash = checksum(sums, name)
  const bin = process.platform === 'win32' ? 'jsa.exe' : 'jsa'
  fs.mkdirSync(dir, { recursive: true })
  const tmp = fs.mkdtempSync(path.join(dir, '.install-'))
  try {
    const file = path.join(tmp, name)
    if (source) fs.copyFileSync(path.join(source, name), file)
    else {
      const url = 'https://github.com/bovinphang/jumpserver-agent-cli/releases/download/v' + version + '/' + name
      execFileSync('curl', ['-q', '-fsSL', '--proto', '=https', '--max-time', '180', '-o', file, url])
    }
    if (digest(file) !== hash) throw new Error('SHA-256 校验失败')
    execFileSync('tar', ['-xf', name, bin], { cwd: tmp })
    const candidate = path.join(tmp, bin)
    if (!fs.lstatSync(candidate).isFile()) throw new Error('无效文件')
    fs.chmodSync(candidate, 0o755)
    const actual = execFileSync(candidate, ['version'], { encoding: 'utf8', timeout: 10000 })
    if (actual.trim() !== 'jsa ' + version) throw new Error('version 不匹配')
    execFileSync(candidate, ['doctor', '--check-storage'], { timeout: 10000 })
    fs.renameSync(candidate, path.join(dir, bin))
  } finally {
    fs.rmSync(tmp, { recursive: true, force: true })
  }
}

if (require.main === module && !fs.existsSync(path.join(__dirname, '..', 'go.mod'))) {
  install(path.join(__dirname, 'bin'), path.join(__dirname, '..', 'checksums.txt'), process.env.JSA_RELEASE_DIR)
}
module.exports = { asset, checksum, digest, install }
