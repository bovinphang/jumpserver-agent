#!/usr/bin/env node
const { spawnSync } = require('node:child_process')
const path = require('node:path')
const bin = process.platform === 'win32' ? 'jsa.exe' : 'jsa'
const child = spawnSync(path.join(__dirname, 'bin', bin), process.argv.slice(2), { stdio: 'inherit' })
if (child.error) console.error('jsa 安装不完整，请检查 npm 安装脚本是否启用')
if (child.signal) process.kill(process.pid, child.signal)
process.exitCode = child.status ?? 1
