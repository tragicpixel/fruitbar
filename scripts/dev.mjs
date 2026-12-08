import { spawn } from 'node:child_process';
import { mkdirSync } from 'node:fs';
import { fileURLToPath } from 'node:url';
import { join } from 'node:path';

const root = fileURLToPath(new URL('../', import.meta.url));
process.chdir(root);
try { process.loadEnvFile(join(root, '.env')); }
catch { console.error('Run node scripts/setup-env.mjs first.'); process.exit(1); }
const bin = join(root, '.tmp', 'bin');
mkdirSync(bin, { recursive: true });
const extension = process.platform === 'win32' ? '.exe' : '';
const children = new Set();
let stopping = false;
function stop(code = 0) {
  if (stopping) return;
  stopping = true;
  process.exitCode = code;
  for (const child of children) child.kill('SIGTERM');
}
process.on('SIGINT', () => stop());
process.on('SIGTERM', () => stop());
function run(command, args, options = {}) {
  return new Promise((resolve, reject) => {
    const child = spawn(command, args, { cwd: root, stdio: 'inherit', env: process.env, ...options });
    children.add(child);
    child.on('error', reject);
    child.on('exit', code => {
      children.delete(child);
      if (code === 0) resolve(); else reject(new Error(`${command} exited with ${code}`));
    });
  });
}
try {
  for (const service of ['migrate', 'orders', 'users', 'products']) {
    await run('go', ['build', '-mod=mod', '-o', join(bin, service + extension), `./cmd/${service}`]);
  }
  if (!stopping) await run(join(bin, 'migrate' + extension), []);
  if (!stopping) {
    await Promise.all([
      ...['orders', 'users', 'products'].map(service => run(join(bin, service + extension), [])),
      run(process.execPath, ['node_modules/vite/bin/vite.js', '--host', '127.0.0.1', '--port', '3000'], { cwd: join(root, 'fruitbar-ui') }),
    ]);
  }
} catch (error) {
  if (!stopping) { console.error(error.message); stop(1); }
}
