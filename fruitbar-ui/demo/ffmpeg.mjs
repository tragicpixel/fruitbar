import path from 'node:path';

export function resolveFFmpegExecutable(executable, cwd = process.cwd()) {
  // Bare names use PATH; explicit paths must survive the export's cwd change.
  const isPath = executable.includes('/') || executable.includes(path.sep) || path.parse(executable).root;
  return isPath ? path.resolve(cwd, executable) : executable;
}
