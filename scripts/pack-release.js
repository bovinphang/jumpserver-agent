const fs = require('node:fs')
const path = require('node:path')
const os = require('node:os')
const { execFileSync, execSync } = require('node:child_process')
const { asset } = require('./install')
const { verify } = require('./verify-release')
const pkg = require('../package.json')

function pack(dir) {
  const { version, license, repository, publishConfig } = pkg
  const sums = verify(dir, version)
  const root = fs.mkdtempSync(path.join(os.tmpdir(), 'jsa-pack-'))
  function packOne(folder) {
    execSync('npm pack --offline --ignore-scripts --silent .', { cwd: folder })
    const file = fs.readdirSync(folder).find(f => f.endsWith('.tgz'))
    fs.copyFileSync(path.join(folder, file), path.join(dir, file))
  }
  try {
    for (const platform of pkg.os) {
      for (const arch of pkg.cpu) {
        const name = pkg.name + '-' + platform + '-' + arch
        if (pkg.optionalDependencies[name] !== version) throw new Error('请同步平台包版本 ' + name)
        const folder = path.join(root, platform + '-' + arch)
        fs.mkdirSync(folder)
        const bin = platform === 'win32' ? 'jsa.exe' : 'jsa'
        const archive = asset(version, platform, arch)
        fs.copyFileSync(path.join(dir, archive), path.join(folder, archive))
        if (platform === 'win32' && process.platform !== 'win32') {
          execFileSync('unzip', ['-q', archive, bin], { cwd: folder })
        } else {
          execFileSync('tar', ['-xf', archive, bin], { cwd: folder })
        }
        if (!fs.lstatSync(path.join(folder, bin)).isFile()) throw new Error('无效文件 ' + bin)
        fs.chmodSync(path.join(folder, bin), 0o755)
        fs.copyFileSync(path.join(__dirname, '../LICENSE'), path.join(folder, 'LICENSE'))
        fs.writeFileSync(path.join(folder, 'package.json'), JSON.stringify({
          name, version, license, repository, publishConfig, os: [platform], cpu: [arch], files: [bin]
        }))
        packOne(folder)
      }
    }
    const main = path.join(root, 'main')
    fs.mkdirSync(path.join(main, 'scripts'), { recursive: true })
    for (const file of ['package.json', 'LICENSE', 'README.md', ...pkg.files]) {
      fs.copyFileSync(file === 'checksums.txt' ? sums : path.join(__dirname, '..', file), path.join(main, file))
    }
    packOne(main)
  } finally {
    fs.rmSync(root, { recursive: true, force: true })
  }
}

if (require.main === module) pack(path.resolve(process.argv[2]))
module.exports = pack
