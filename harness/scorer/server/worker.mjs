// Worker process that loads the subject and calls parse for each request, so
// that the server can kill a call that does not return or runs out of heap.
// Usage (forked by server.mjs): worker.mjs <subject dir copy> <typescript module path>
import util from 'node:util';
import { load } from './load.mjs';

// A Promise that parse returns is not awaited (formal-plan.md 1.4), so its
// rejection is not an error of the call.
process.on('unhandledRejection', () => {});

// The worker ends with the server.
process.on('disconnect', () => process.exit(0));

let parse;
try {
  parse = await load(process.argv[2], process.argv[3]);
  process.send({ ready: true });
} catch (e) {
  process.send({ uncallable: e instanceof Error ? `${e.name}: ${e.message}` : String(e), stack: String(e && e.stack) });
}

process.on('message', ({ input, mode }) => {
  let res;
  const start = process.hrtime.bigint();
  try {
    const value = mode === null ? parse(input) : parse(input, mode);
    const nanos = Number(process.hrtime.bigint() - start);
    res = { result: 'accept', nanos, value: util.inspect(value, { depth: 4, breakLength: Infinity }) };
  } catch (e) {
    res = { result: 'reject', nanos: Number(process.hrtime.bigint() - start) };
  }
  process.send(res);
});
