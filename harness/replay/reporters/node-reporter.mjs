// node:test reporter for replay (DR-090): writes one JSON line per finished
// test case with its full name (enclosing suites joined by " > "), file, and
// whether it passed. Suites (describe) are not test cases; tests that did
// not run (skip, todo) are left out.
export default async function* reporter(source) {
  const stack = new Map(); // file -> names by nesting level
  for await (const event of source) {
    const d = event.data;
    if (event.type === 'test:start') {
      const names = stack.get(d.file) ?? [];
      names.length = d.nesting;
      names[d.nesting] = d.name;
      stack.set(d.file, names);
      continue;
    }
    if (event.type !== 'test:pass' && event.type !== 'test:fail') continue;
    if (d.details && d.details.type === 'suite') continue;
    if (d.skip !== undefined || d.todo !== undefined) continue; // not run
    const names = (stack.get(d.file) ?? []).slice(0, d.nesting);
    yield JSON.stringify({ framework: 'node:test', file: d.file ?? null, name: [...names, d.name].join(' > '), passed: event.type === 'test:pass' }) + '\n';
  }
}
