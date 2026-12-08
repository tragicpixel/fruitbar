// @vitest-environment node
import { execFileSync } from 'node:child_process';
import { chmodSync, copyFileSync, linkSync, mkdirSync, mkdtempSync, rmSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import { afterAll, beforeAll, expect, it } from 'vitest';
import { resolveFFmpegExecutable } from './ffmpeg.mjs';

let temporaryDirectory;
let toolsDirectory;
let outputDirectory;
let executable;
const extension = process.platform === 'win32' ? '.exe' : '';
const launch = (command, cwd, env = process.env) => execFileSync(command,
  ['-e', 'process.stdout.write("ready")'], { cwd, env, encoding: 'utf8' });

beforeAll(() => {
  temporaryDirectory = mkdtempSync(path.join(os.tmpdir(), 'fruitbar ffmpeg '));
  toolsDirectory = path.join(temporaryDirectory, 'tools with spaces');
  outputDirectory = path.join(temporaryDirectory, 'recording output');
  mkdirSync(toolsDirectory);
  mkdirSync(outputDirectory);
  executable = path.join(toolsDirectory, `ffmpeg${extension}`);
  // Node stands in for FFmpeg so these tests run without video tooling.
  copyFileSync(process.execPath, executable);
  chmodSync(executable, 0o755);
  linkSync(executable, path.join(toolsDirectory, `custom-ffmpeg${extension}`));
});

afterAll(() => {
  if (temporaryDirectory) rmSync(temporaryDirectory, { recursive: true, force: true });
});

it.each([`tools with spaces${path.sep}ffmpeg${extension}`, `./tools with spaces/ffmpeg${extension}`])(
  'keeps relative executable %s usable after switching to the recording directory', relativeExecutable => {
    expect(launch(relativeExecutable, temporaryDirectory)).toBe('ready');
    const resolved = resolveFFmpegExecutable(relativeExecutable, temporaryDirectory);
    expect(launch(resolved, outputDirectory)).toBe('ready');
  });

it('accepts an absolute executable path containing spaces', () => {
  const resolved = resolveFFmpegExecutable(executable, temporaryDirectory);
  expect(launch(resolved, outputDirectory)).toBe('ready');
});

it.each(['ffmpeg', 'custom-ffmpeg'])('preserves PATH lookup for %s', name => {
  const pathKey = Object.keys(process.env).find(key => key.toLowerCase() === 'path') || 'PATH';
  const env = { ...process.env, [pathKey]: `${toolsDirectory}${path.delimiter}${process.env[pathKey] || ''}` };
  const resolved = resolveFFmpegExecutable(name, temporaryDirectory);
  expect(launch(resolved, outputDirectory, env)).toBe('ready');
});
