const fs = require('node:fs')
const path = require('node:path')
const { asset, checksum, digest } = require('../packaging/npm/install')

function channel(tag) {
  if (!/^v\d+\.\d+\.\d+(-(beta|rc)\.\d+)?$/.test(tag)) throw new Error('无效标签')
  return tag.includes('-') ? 'next' : 'latest'
}

function verify(dir, version) {
  const sums = path.join(dir, 'checksums.txt')
  if (fs.readFileSync(sums, 'utf8').trim().split(/\r?\n/).length !== 6) {
    throw new Error('checksums.txt 应包含六份归档')
  }
  for (const platform of ['linux', 'darwin', 'win32']) {
    for (const arch of ['arm64', 'x64']) {
      const name = asset(version, platform, arch)
      if (checksum(sums, name) !== digest(path.join(dir, name))) throw new Error(name + ' 校验失败')
    }
  }
  return sums
}

if (require.main === module) {
  const [, , dir, tag] = process.argv
  const target = channel(tag)
  const pkg = require('../packaging/npm/package.json')
  if ('v' + pkg.version !== tag) throw new Error('npm 版本与标签不符')
  const sums = verify(dir, pkg.version)
  fs.copyFileSync(sums, path.resolve(__dirname, '../packaging/npm/checksums.txt'))
  console.log('校验通过，npm 演练渠道 ' + target)
}
module.exports = { channel, verify }
