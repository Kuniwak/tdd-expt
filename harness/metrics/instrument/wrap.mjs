// Wraps the parse exported by src/index.ts so that every call made while the
// tests run is appended to $TDDEXPT_PARSE_LOG with its outcome (formal-plan.md
// 3.7, F5 quality axis). The original module moves next to it.
// The wrapper is not type checked, so that a test script that runs the
// subject's tsc first still runs. When that tsc emits the JavaScript the
// tests load, the wrapper imports the moved module by the .js name tsc keeps
// in its output; otherwise by its .ts name, which node and vitest load.
// The wrapper keeps parse's own type, so that tests compiled by that tsc
// still type check.
// Usage: node wrap.mjs <subject dir>
import fs from 'node:fs';
import path from 'node:path';

const root = process.argv[2];
const entry = path.join(root, 'src', 'index.ts');
const moved = path.join(root, 'src', '__tddexpt_index.ts');
const ext = builtByTsc(root) ? '.js' : '.ts';
fs.renameSync(entry, moved);
fs.writeFileSync(entry, `// @ts-nocheck
import * as __m from './__tddexpt_index${ext}';
export * from './__tddexpt_index${ext}';
export default (__m as any).default;
export const parse = (function (...args: any[]): any {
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
}) as typeof __m.parse;
`);

// builtByTsc reports whether the test script (with the npm scripts it runs)
// runs tsc and the tsconfig lets tsc emit.
function builtByTsc(dir) {
  let scripts = {};
  try { scripts = JSON.parse(fs.readFileSync(path.join(dir, 'package.json'), 'utf8')).scripts || {}; } catch { return false; }
  const seen = new Set();
  const runsTsc = (name) => {
    if (seen.has(name) || typeof scripts[name] !== 'string') return false;
    seen.add(name);
    const s = scripts[name];
    if (/(^|[\s;&|(])(npx\s+)?tsc(\s|$|[;&|)])/.test(s) && !/--noEmit\b/.test(s)) return true;
    return [...s.matchAll(/npm\s+run(?:-script)?\s+([\w:.-]+)/g)].some((m) => runsTsc(m[1]));
  };
  if (!runsTsc('test')) return false;
  try {
    const opts = JSON.parse(stripJsonComments(fs.readFileSync(path.join(dir, 'tsconfig.json'), 'utf8'))).compilerOptions || {};
    return opts.noEmit !== true;
  } catch { return true; }
}

// stripJsonComments removes the comments and trailing commas tsconfig allows.
function stripJsonComments(s) {
  let out = '';
  for (let i = 0; i < s.length; i++) {
    const c = s[i];
    if (c === '"') {
      let j = i + 1;
      while (j < s.length && s[j] !== '"') j += s[j] === '\\' ? 2 : 1;
      out += s.slice(i, j + 1); i = j;
    } else if (c === '/' && s[i + 1] === '/') {
      while (i < s.length && s[i] !== '\n') i++;
      out += '\n';
    } else if (c === '/' && s[i + 1] === '*') {
      i += 2; while (i < s.length && !(s[i] === '*' && s[i + 1] === '/')) i++; i++;
    } else out += c;
  }
  return out.replace(/,(\s*[}\]])/g, '$1');
}
