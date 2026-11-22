// node:test reporter for replay (DR-090): writes one JSON line per finished
// test case: its name path, file, and whether it passed. Suites (describe)
// are skipped; only leaf tests are test cases.
export default async function* reporter(source) {
  for await (const event of source) {
    if (event.type !== 'test:pass' && event.type !== 'test:fail') continue;
    const d = event.data;
    if (d.details && d.details.type === 'suite') continue;
    yield JSON.stringify({ framework: 'node:test', file: d.file ?? null, name: d.name, nesting: d.nesting, passed: event.type === 'test:pass' }) + '\n';
  }
}
