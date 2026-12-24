const fs = require('node:fs')
const path = require('node:path')
const { createHash } = require('node:crypto')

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

module.exports = { asset, checksum, digest }
