// Worker thread that loads the subject and calls parse for each request, so
// that the server can terminate a call that does not return.
import { parentPort, workerData } from 'node:worker_threads';
import util from 'node:util';
import { load } from './load.mjs';

let parse;
try {
  parse = await load(workerData.dir, workerData.typescript);
  parentPort.postMessage({ ready: true });
} catch (e) {
  parentPort.postMessage({ uncallable: e instanceof Error ? `${e.name}: ${e.message}` : String(e), stack: String(e && e.stack) });
}

parentPort.on('message', ({ input, mode }) => {
  let res;
  try {
    const value = mode === null ? parse(input) : parse(input, mode);
    res = { result: 'accept', value: util.inspect(value, { depth: 4, breakLength: Infinity }) };
  } catch (e) {
    res = { result: 'reject' };
  }
  parentPort.postMessage(res);
});
