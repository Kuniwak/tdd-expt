// Instruments the body files of a subject in place for branch coverage
// (formal-plan.md 3.7, F5 speed axis) and wraps parse to log its calls
// (F5 quality axis). Framework-independent: every process that loads a body
// file writes its counters when it exits.
// Usage: node instrument.mjs <subject dir> <out dir> <body file>...
import fs from 'node:fs';
import path from 'node:path';
import { createInstrumenter } from 'istanbul-lib-instrument';

const [root, outDir, ...files] = process.argv.slice(2);
fs.mkdirSync(outDir, { recursive: true });

// Writes the counters once when the process exits. Workers that the test
// runner stops with SIGTERM (vitest's forks pool) do not emit 'exit', so the
// hook also writes on SIGTERM and then re-raises it with the default action.
const hook = `
;(() => { const g = globalThis; if (g.__tddExptCovHook) return; g.__tddExptCovHook = 1;
  const p = g.process; if (!p || !p.getBuiltinModule) return;
  const fs = p.getBuiltinModule('fs'); const wt = p.getBuiltinModule('worker_threads');
  let written = false;
  const write = () => { if (written) return; written = true; try { fs.writeFileSync(${JSON.stringify(outDir)} + '/cov-' + p.pid + '-' + wt.threadId + '-' + Date.now() + '-' + Math.random().toString(36).slice(2) + '.json', JSON.stringify(g.__coverage__ || {})); } catch {} };
  p.on('exit', write);
  p.once('SIGTERM', () => { write(); p.kill(p.pid, 'SIGTERM'); });
})();
`;

const baseline = {};
for (const rel of files) {
  const abs = path.join(root, rel);
  const code = fs.readFileSync(abs, 'utf8');
  const plugins = /\.tsx$/.test(rel) ? ['typescript', 'jsx'] : /\.[cm]?tsx?$/.test(rel) ? ['typescript'] : ['jsx'];
  const instrumenter = createInstrumenter({ esModules: true, parserPlugins: plugins, compact: false, produceSourceMap: false, autoWrap: true });
  const out = instrumenter.instrumentSync(code, rel);
  baseline[rel] = instrumenter.lastFileCoverage();
  // The subject's own type check (tsc in its test script) must not reject
  // the counters or the hook, which are not typed.
  fs.writeFileSync(abs, '// @ts-nocheck\n' + out + hook);
}
fs.writeFileSync(path.join(outDir, 'baseline.json'), JSON.stringify(baseline));
