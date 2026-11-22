// Pooled, blinded count of the test frameworks chosen in survey trials
// (DR-091). Usage: node framework-survey.mjs <typescript module> <work dir>...
//
// Test-side code is every code file not reachable by imports from
// src/index.ts. The script counts, over trials whose test-side code imports
// the body, the external modules (npm packages and node:test) that test-side
// code imports, and the trials with test-side files that import the body but
// no external module (candidates for hand-written tests). It prints only
// pooled counts: no trial is named, so the groups are not visible.
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const ts = require(process.argv[2]);
const dirs = process.argv.slice(3).map((d) => path.resolve(d));

function codeFiles(dir) {
  const out = [];
  for (const e of fs.readdirSync(dir, { withFileTypes: true })) {
    if (e.name === 'node_modules' || e.name === '.git') continue;
    const p = path.join(dir, e.name);
    if (e.isDirectory()) out.push(...codeFiles(p));
    else if (/\.(ts|tsx|mts|cts|js|mjs|cjs)$/.test(e.name) && !e.name.endsWith('.d.ts')) out.push(p);
  }
  return out;
}

function imports(file) {
  return ts.preProcessFile(fs.readFileSync(file, 'utf8'), true, true).importedFiles.map((f) => f.fileName);
}

// resolve maps a relative specifier to a file of the trial, as scoring does.
function resolve(from, spec, files) {
  if (!spec.startsWith('./') && !spec.startsWith('../')) return null;
  const base = path.resolve(path.dirname(from), spec.replace(/\.(ts|js|mjs|cjs)$/, ''));
  for (const ext of ['.ts', '.tsx', '.mts', '.js', '.mjs', '/index.ts']) {
    if (files.has(base + ext)) return base + ext;
  }
  return files.has(path.resolve(path.dirname(from), spec)) ? path.resolve(path.dirname(from), spec) : null;
}

function external(spec) {
  if (spec.startsWith('.') || spec.startsWith('/')) return null;
  if (spec.startsWith('node:')) return spec === 'node:test' ? 'node:test' : null;
  const parts = spec.split('/');
  return spec.startsWith('@') ? parts.slice(0, 2).join('/') : parts[0];
}

const moduleTrials = new Map();
let denominator = 0;
let handwritten = 0;
let noEntry = 0;
for (const dir of dirs) {
  const entry = path.join(dir, 'src', 'index.ts');
  const all = codeFiles(dir);
  const files = new Set(all);
  if (!files.has(entry)) { noEntry++; continue; }
  const body = new Set();
  const queue = [entry];
  while (queue.length) {
    const f = queue.pop();
    if (body.has(f)) continue;
    body.add(f);
    for (const s of imports(f)) {
      const r = resolve(f, s, files);
      if (r) queue.push(r);
    }
  }
  const testSide = all.filter((f) => !body.has(f));
  const importsBody = (f) => imports(f).some((s) => body.has(resolve(f, s, files)));
  const testers = testSide.filter(importsBody);
  if (testers.length === 0) continue;
  denominator++;
  const mods = new Set();
  for (const f of testSide) for (const s of imports(f)) { const m = external(s); if (m) mods.add(m); }
  for (const m of mods) moduleTrials.set(m, (moduleTrials.get(m) || 0) + 1);
  if (testers.some((f) => imports(f).every((s) => !external(s)))) handwritten++;
}
console.log(`trials: ${dirs.length}; without src/index.ts: ${noEntry}; with test-side code importing the body: ${denominator}`);
console.log('external modules imported by test-side code (trials):');
for (const [m, n] of [...moduleTrials].sort((a, b) => b[1] - a[1])) console.log(`  ${m}: ${n}`);
console.log(`trials with test-side files importing the body but no external module: ${handwritten}`);
