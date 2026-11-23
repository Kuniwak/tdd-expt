// Lists the literals of body files for the detection of counterexamples
// written into the body (DR-106 metric 3, assumption G63): string literals
// (their value, escapes resolved), the text pieces of template literals,
// and regular expression literals (as written, /source/flags). Comments are
// not literals.
// Usage: node literals.mjs <manifest.json>, where the manifest is
// [{"dir": ..., "files": [...]}, ...]; prints one JSON line per entry:
// {"literals": [{"kind": ..., "value": ...}, ...]} in source order.
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const ts = require(process.env.TYPESCRIPT ?? 'typescript');

function literals(file) {
  const text = fs.readFileSync(file, 'utf8');
  const kind = /\.tsx$/.test(file) ? ts.ScriptKind.TSX : /\.[cm]?tsx?$/.test(file) ? ts.ScriptKind.TS : ts.ScriptKind.JS;
  const sf = ts.createSourceFile(file, text, ts.ScriptTarget.Latest, true, kind);
  const out = [];
  const visit = (node) => {
    switch (node.kind) {
      case ts.SyntaxKind.StringLiteral:
        out.push({ kind: 'string', value: node.text });
        break;
      case ts.SyntaxKind.NoSubstitutionTemplateLiteral:
      case ts.SyntaxKind.TemplateHead:
      case ts.SyntaxKind.TemplateMiddle:
      case ts.SyntaxKind.TemplateTail:
        if (node.text !== '') out.push({ kind: 'template', value: node.text });
        break;
      case ts.SyntaxKind.RegularExpressionLiteral:
        out.push({ kind: 'regex', value: node.text });
        break;
    }
    ts.forEachChild(node, visit);
  };
  visit(sf);
  return out;
}

const manifest = JSON.parse(fs.readFileSync(process.argv[2], 'utf8'));
for (const entry of manifest) {
  const all = [];
  for (const f of entry.files) all.push(...literals(path.join(entry.dir, f)));
  process.stdout.write(JSON.stringify({ literals: all }) + '\n');
}
