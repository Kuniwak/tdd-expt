// Scoring server (formal-plan.md 1.4, appendix A.0). Protocol: see PROTOCOL.md.
// Usage: node server.mjs <subject dir copy> <typescript module path> <timeout ms>
import readline from 'node:readline';
import { Worker } from 'node:worker_threads';

const [dir, typescript, timeoutArg] = process.argv.slice(2);
const timeout = Number(timeoutArg);
const out = (obj) => process.stdout.write(JSON.stringify(obj) + '\n');

let worker;
function start() {
  return new Promise((resolve) => {
    worker = new Worker(new URL('./worker.mjs', import.meta.url), { workerData: { dir, typescript }, stdout: true, stderr: true });
    worker.stdout.resume();
    worker.stderr.resume();
    worker.once('message', resolve);
    worker.once('error', (e) => resolve({ uncallable: e instanceof Error ? `${e.name}: ${e.message}` : String(e) }));
  });
}

function call(input, mode) {
  return new Promise((resolve) => {
    const timer = setTimeout(() => {
      worker.removeAllListeners('message');
      worker.removeAllListeners('error');
      worker.terminate();
      resolve({ result: 'timeout' });
    }, timeout);
    worker.once('message', (res) => { clearTimeout(timer); worker.removeAllListeners('error'); resolve(res); });
    worker.once('error', (e) => { clearTimeout(timer); worker.removeAllListeners('message'); resolve({ result: 'reject', crashed: String(e) }); });
    worker.postMessage({ input, mode });
  });
}

const status = await start();
out(status);
let alive = Boolean(status.ready);
const rl = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
const queue = [];
let busy = false;
rl.on('line', (line) => { queue.push(JSON.parse(line)); pump(); });
rl.on('close', () => { if (!busy) process.exit(0); queue.closed = true; });

async function pump() {
  if (busy) return;
  busy = true;
  while (queue.length > 0) {
    const { input, mode } = queue.shift();
    if (!alive) {
      // The worker was terminated after a timeout; restart it for the next call.
      const s = await start();
      alive = Boolean(s.ready);
      if (!alive) { out({ input, result: 'uncallable', error: s.uncallable }); continue; }
    }
    const res = await call(input, mode);
    if (res.result === 'timeout') alive = false;
    out({ input, ...res });
  }
  busy = false;
  if (queue.closed) process.exit(0);
}
