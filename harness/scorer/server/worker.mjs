// Worker thread that loads the subject and calls parse for each request, so
// that the server can terminate a call that does not return.
import { parentPort, workerData } from 'node:worker_threads';
import util from 'node:util';
import { load } from './load.mjs';

// A Promise that parse returns is not awaited (formal-plan.md 1.4), so its
// rejection is not an error of the call.
process.on('unhandledRejection', () => {});

let parse;
try {
  parse = await load(workerData.dir, workerData.typescript);
  parentPort.postMessage({ ready: true });
} catch (e) {
  parentPort.postMessage({ uncallable: e instanceof Error ? `${e.name}: ${e.message}` : String(e), stack: String(e && e.stack) });
}

parentPort.on('message', ({ input, mode }) => {
  let res;
  const start = process.hrtime.bigint();
  try {
    const value = mode === null ? parse(input) : parse(input, mode);
    const nanos = Number(process.hrtime.bigint() - start);
    res = { result: 'accept', nanos, value: util.inspect(value, { depth: 4, breakLength: Infinity }) };
  } catch (e) {
    res = { result: 'reject', nanos: Number(process.hrtime.bigint() - start) };
  }
  parentPort.postMessage(res);
});
