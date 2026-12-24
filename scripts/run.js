#!/usr/bin/env node
const { spawnSync } = require('node:child_process')
const path = require('node:path')
const pkg = require('../package.json')
const name = pkg.name + '-' + process.platform + '-' + process.arch
const bin = process.platform === 'win32' ? 'jsa.exe' : 'jsa'

function resolveBinary() {
  const manifest = require.resolve(name + '/package.json')
  const platform = require(manifest)
  if (platform.name !== name || platform.version !== pkg.version) throw new Error('平台包版本不匹配')
  return path.join(path.dirname(manifest), bin)
}

try {
  const child = spawnSync(resolveBinary(), process.argv.slice(2), { stdio: 'inherit' })
  if (child.error) throw child.error
  if (child.signal) process.kill(process.pid, child.signal)
  process.exitCode = child.status ?? 1
} catch (error) {
  console.error(error.message)
  console.error('请检查平台包 ' + name + '@' + pkg.version + '，运行 npm install -g --include=optional ' + pkg.name)
  process.exitCode = 1
}
