// Oracle server for TypeScript (formal-plan.md 1.3). Protocol: see ../PROTOCOL.md.
const readline = require('readline');
const ts = require('typescript');

function accepts(input) {
  const src = `/** @type {${input}} */\nvar x;`;
  const sf = ts.createSourceFile('a.js', src, ts.ScriptTarget.Latest, true, ts.ScriptKind.JS);
  if ((sf.jsDocDiagnostics || []).length > 0 || sf.parseDiagnostics.length > 0) {
    return false;
  }
  const tag = ts.getJSDocTags(sf.statements[0])[0];
  const type = tag && tag.typeExpression && tag.typeExpression.type;
  if (!type) {
    return false;
  }
  return src.slice(type.pos, type.end).trim() === input.trim();
}

const rl = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
rl.on('line', (line) => {
  const input = JSON.parse(line);
  let res;
  try {
    res = { input, accepted: accepts(input) };
  } catch (e) {
    res = { input, error: String(e) };
  }
  process.stdout.write(JSON.stringify(res) + '\n');
});
