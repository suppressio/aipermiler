#!/usr/bin/env node
// scripts/package.js — `npm run package`: the packages of this platform, unpublished.
// Linux goes through scripts/package-linux.js (AppImage, the app's .deb without a core,
// the core's .deb and tarball, #373); the other platforms through electron-builder.
// Run after `npm run build` and `npm run build:core`.

const { spawnSync } = require('child_process');
const path = require('path');

const npx = process.platform === 'win32' ? 'npx.cmd' : 'npx';
const [command, args] = process.platform === 'linux'
  ? [process.execPath, [path.join(__dirname, 'package-linux.js')]]
  : [npx, ['electron-builder', '--publish=never']];
const result = spawnSync(command, args, { cwd: path.join(__dirname, '..'), stdio: 'inherit', shell: process.platform === 'win32' });
process.exit(result.status ?? 1);
