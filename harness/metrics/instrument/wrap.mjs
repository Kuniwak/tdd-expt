// Wraps the parse exported by src/index.ts so that every call made while the
// tests run is appended to $TDDEXPT_PARSE_LOG with its outcome (formal-plan.md
// 3.7, F5 quality axis). The original module moves next to it.
// Usage: node wrap.mjs <subject dir>
import fs from 'node:fs';
import path from 'node:path';

const root = process.argv[2];
const entry = path.join(root, 'src', 'index.ts');
const moved = path.join(root, 'src', '__tddexpt_index.ts');
fs.renameSync(entry, moved);
fs.writeFileSync(entry, `import * as __m from './__tddexpt_index.ts';
export * from './__tddexpt_index.ts';
export default (__m as any).default;
export function parse(...args: any[]): any {
  let accepted = true;
  try {
    return (__m as any).parse(...args);
  } catch (e) {
    accepted = false;
    throw e;
  } finally {
    const log = process.env.TDDEXPT_PARSE_LOG;
    if (log && typeof args[0] === 'string') {
      process.getBuiltinModule('fs').appendFileSync(log, JSON.stringify({ input: args[0], mode: typeof args[1] === 'string' ? args[1] : null, nargs: args.length, accepted }) + '\\n');
    }
  }
}
`);
