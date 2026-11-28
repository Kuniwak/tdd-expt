// vitest reporter for replay (DR-090): writes one JSON line per test case:
// its full name (suites joined by " > "), file, and whether it passed.
// Tests that did not run (skipped, todo) are left out.
// Uses the reporter API of vitest 3 and later (onTestRunEnd), and that of
// vitest 2 (onFinished) when the run has no onTestRunEnd (DR-136). Where
// both are called, the lines of onTestRunEnd are kept.
import fs from 'node:fs';

export default class ReplayReporter {
  onTestRunEnd(testModules) {
    this.ended = true;
    const lines = [];
    for (const m of testModules) {
      for (const t of m.children.allTests()) {
        const state = t.result().state;
        if (state !== 'passed' && state !== 'failed') continue; // skipped or todo: not run
        lines.push(JSON.stringify({ framework: 'vitest', file: m.moduleId, name: t.fullName, passed: state === 'passed' }));
      }
    }
    write(lines);
  }

  onFinished(files) {
    if (this.ended || !Array.isArray(files)) return;
    const lines = [];
    const walk = (file, tasks, names) => {
      for (const t of tasks || []) {
        if (t.type === 'suite') {
          walk(file, t.tasks, [...names, t.name]);
          continue;
        }
        const state = t.result && t.result.state;
        if (t.type !== 'test' || (state !== 'pass' && state !== 'fail')) continue;
        lines.push(JSON.stringify({ framework: 'vitest', file: file.filepath, name: [...names, t.name].join(' > '), passed: state === 'pass' }));
      }
    };
    for (const f of files) walk(f, f.tasks, []);
    write(lines);
  }
}

function write(lines) {
  fs.writeFileSync(process.env.REPLAY_OUT, lines.join('\n') + (lines.length ? '\n' : ''));
}
