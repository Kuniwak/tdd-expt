// vitest reporter for replay (DR-090): writes one JSON line per test case:
// its full name (suites joined by " > "), file, and whether it passed.
// Uses the reporter API of vitest 3 and later (onTestRunEnd).
import fs from 'node:fs';

export default class ReplayReporter {
  onTestRunEnd(testModules) {
    const lines = [];
    for (const m of testModules) {
      for (const t of m.children.allTests()) {
        lines.push(JSON.stringify({ framework: 'vitest', file: m.moduleId, name: t.fullName, passed: t.result().state === 'passed' }));
      }
    }
    fs.writeFileSync(process.env.REPLAY_OUT, lines.join('\n') + (lines.length ? '\n' : ''));
  }
}
