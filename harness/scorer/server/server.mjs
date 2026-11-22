// Scoring server (formal-plan.md 1.4, appendix A.0). Protocol: see PROTOCOL.md.
// Usage: node server.mjs <subject dir copy> <typescript module path> <timeout ms>
import readline from 'node:readline';
import { fork } from 'node:child_process';
import { fileURLToPath } from 'node:url';

const [dir, typescript, timeoutArg] = process.argv.slice(2);
const timeout = Number(timeoutArg);
const heapMb = 512;
const out = (obj) => process.stdout.write(JSON.stringify(obj) + '\n');

const text = (e) => (e instanceof Error ? `${e.name}: ${e.message}` : String(e));

// worker is the current worker process, alive whether it can take the next
// call, and pending the resolver of the call in progress, if any. Every
// worker keeps its error and exit listeners for its whole life, so a worker
// that fails between calls (a timer that throws or exits after parse
// answered) is restarted before the next call instead of breaking the
// server. The worker is a child process, not a thread: running out of heap
// can end the whole process (a Map that keeps growing), and then only the
// child ends (assumption G43).
let worker;
let alive = false;
let pending = null;

// start loads the subject in a new worker. Loading that fails, ends the
// worker, or takes longer than the time limit makes parse uncallable.
function start() {
  return new Promise((resolve) => {
    // The heap limit makes a call that keeps allocating uncallable instead
    // of exhausting the container's memory (assumption G43).
    const w = fork(fileURLToPath(new URL('./worker.mjs', import.meta.url)), [dir, typescript], {
      execArgv: [`--max-old-space-size=${heapMb}`], stdio: ['ignore', 'pipe', 'pipe', 'ipc'],
    });
    worker = w;
    w.stdout.resume();
    w.stderr.resume();
    let loaded = false;
    const settle = (status) => {
      if (loaded) return false;
      loaded = true;
      clearTimeout(timer);
      resolve(status);
      return true;
    };
    const timer = setTimeout(() => { settle({ uncallable: `loading src/index.ts took longer than ${timeout} ms` }); w.kill('SIGKILL'); }, timeout);
    const fail = (error) => {
      if (w === worker) alive = false;
      if (settle({ uncallable: error })) return;
      if (w === worker && pending) pending({ result: 'uncallable', error });
    };
    w.on('message', (m) => {
      if (settle(m)) {
        if (!m.ready) w.kill('SIGKILL'); // a worker that could not load is not kept
        return;
      }
      if (w === worker && pending) pending(m);
    });
    w.on('error', (e) => fail(text(e)));
    w.on('exit', (code, signal) => fail(`parse ended the process with ${code === null ? `signal ${signal}` : `exit code ${code}`}`));
  });
}

// call calls parse in the worker. A call that ends the worker without an
// answer (process.exit, running out of memory) makes parse uncallable
// (formal-plan.md 3.6); the worker is restarted before the next call.
function call(input, mode) {
  return new Promise((resolve) => {
    const done = (res) => {
      clearTimeout(timer);
      pending = null;
      resolve(res);
    };
    const timer = setTimeout(() => { done({ result: 'timeout' }); alive = false; worker.kill('SIGKILL'); }, timeout);
    pending = done;
    worker.send({ input, mode });
  });
}

const status = await start();
out(status);
alive = Boolean(status.ready);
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
      // The worker was terminated after a timeout or failed; restart it.
      const s = await start();
      alive = Boolean(s.ready);
      if (!alive) { out({ input, result: 'uncallable', error: s.uncallable }); continue; }
    }
    const res = await call(input, mode);
    if (res.result === 'timeout' || res.result === 'uncallable') alive = false;
    out({ input, ...res });
  }
  busy = false;
  if (queue.closed) process.exit(0);
}
