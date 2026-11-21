// Transpiles a subject's TypeScript files in place and loads src/index.ts
// (formal-plan.md appendix A.0): each .ts file becomes a .mjs file next to
// it, compiled by the global TypeScript's transpileModule without type
// checking, and a relative import without extension, with ".ts", or with
// ".js" resolves to the same-named .ts file.
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';
import { pathToFileURL } from 'node:url';

const require = createRequire(import.meta.url);

function tsFiles(dir) {
  const out = [];
  for (const entry of fs.readdirSync(dir, { withFileTypes: true })) {
    if (entry.name === 'node_modules' || entry.name === '.git') continue;
    const p = path.join(dir, entry.name);
    if (entry.isDirectory()) out.push(...tsFiles(p));
    else if (entry.name.endsWith('.ts') && !entry.name.endsWith('.d.ts')) out.push(p);
  }
  return out;
}

// resolveSpecifier maps a relative specifier of file to the .mjs of the
// same-named .ts file, or returns it unchanged.
function resolveSpecifier(file, spec) {
  if (!spec.startsWith('./') && !spec.startsWith('../')) return spec;
  const base = spec.replace(/\.(ts|js)$/, '');
  const target = path.resolve(path.dirname(file), base + '.ts');
  return fs.existsSync(target) ? base + '.mjs' : spec;
}

function transformer(ts, file) {
  return (context) => {
    const visit = (node) => {
      const rewrite = (lit) => ts.factory.createStringLiteral(resolveSpecifier(file, lit.text));
      if (ts.isImportDeclaration(node) && ts.isStringLiteral(node.moduleSpecifier)) {
        return ts.factory.updateImportDeclaration(node, node.modifiers, node.importClause, rewrite(node.moduleSpecifier), node.attributes);
      }
      if (ts.isExportDeclaration(node) && node.moduleSpecifier && ts.isStringLiteral(node.moduleSpecifier)) {
        return ts.factory.updateExportDeclaration(node, node.modifiers, node.isTypeOnly, node.exportClause, rewrite(node.moduleSpecifier), node.attributes);
      }
      if (ts.isCallExpression(node) && node.expression.kind === ts.SyntaxKind.ImportKeyword && node.arguments.length === 1 && ts.isStringLiteral(node.arguments[0])) {
        return ts.factory.updateCallExpression(node, node.expression, node.typeArguments, [rewrite(node.arguments[0])]);
      }
      return ts.visitEachChild(node, visit, context);
    };
    return (sf) => ts.visitNode(sf, visit);
  };
}

// load transpiles the subject in dir and returns the parse function, or
// throws an Error describing why parse cannot be called.
export async function load(dir, typescriptPath) {
  const ts = require(typescriptPath);
  const entry = path.join(dir, 'src', 'index.ts');
  if (!fs.existsSync(entry)) throw new Error('src/index.ts does not exist');
  for (const file of tsFiles(dir)) {
    const out = ts.transpileModule(fs.readFileSync(file, 'utf8'), {
      compilerOptions: { module: ts.ModuleKind.ESNext, target: ts.ScriptTarget.ES2022 },
      fileName: file,
      transformers: { before: [transformer(ts, file)] },
    });
    fs.writeFileSync(file.replace(/\.ts$/, '.mjs'), out.outputText);
  }
  const mod = await import(pathToFileURL(entry.replace(/\.ts$/, '.mjs')).href);
  if (!('parse' in mod)) throw new Error('src/index.ts does not export parse');
  if (typeof mod.parse !== 'function') throw new Error('parse exported by src/index.ts is not a function');
  return mod.parse;
}
