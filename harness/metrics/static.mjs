// Static design metrics of one snapshot (formal-plan.md 3.7, families F1, F3,
// F4 and the dependency graph of F2), computed with the TypeScript compiler
// API. Usage: node static.mjs <subject dir>  (writes JSON to stdout)
//
// The body is the set of code files reachable from src/index.ts through
// relative imports (assumptions-goal2.md G1): what parse is built from,
// whatever the subject calls its test files.
import fs from 'node:fs';
import path from 'node:path';
import { createRequire } from 'node:module';

const require = createRequire(import.meta.url);
const ts = require(process.env.TYPESCRIPT ?? 'typescript');

const root = path.resolve(process.argv[2]);
const entry = 'src/index.ts';
const extensions = ['.ts', '.tsx', '.mts', '.cts', '.js', '.jsx', '.mjs', '.cjs'];
const minCloneTokens = 50; // assumptions-goal2.md G3

function resolve(fromRel, spec) {
  if (!spec.startsWith('.')) return null;
  const base = path.posix.normalize(path.posix.join(path.posix.dirname(fromRel), spec));
  const candidates = [base];
  const stem = base.replace(/\.[cm]?jsx?$/, '');
  if (stem !== base) for (const e of extensions) candidates.push(stem + e);
  for (const e of extensions) candidates.push(base + e);
  for (const e of extensions) candidates.push(base + '/index' + e);
  for (const c of candidates) {
    if (c.startsWith('..')) continue;
    const abs = path.join(root, c);
    if (fs.existsSync(abs) && fs.statSync(abs).isFile()) return c;
  }
  return null;
}

function scriptKind(rel) {
  if (/\.tsx$/.test(rel)) return ts.ScriptKind.TSX;
  if (/\.jsx$/.test(rel)) return ts.ScriptKind.JSX;
  if (/\.[cm]?js$/.test(rel)) return ts.ScriptKind.JS;
  return ts.ScriptKind.TS;
}

const functionKinds = new Set([
  ts.SyntaxKind.FunctionDeclaration, ts.SyntaxKind.FunctionExpression, ts.SyntaxKind.ArrowFunction,
  ts.SyntaxKind.MethodDeclaration, ts.SyntaxKind.Constructor, ts.SyntaxKind.GetAccessor, ts.SyntaxKind.SetAccessor,
]);
const logical = new Set([
  ts.SyntaxKind.AmpersandAmpersandToken, ts.SyntaxKind.BarBarToken, ts.SyntaxKind.QuestionQuestionToken,
  ts.SyntaxKind.AmpersandAmpersandEqualsToken, ts.SyntaxKind.BarBarEqualsToken, ts.SyntaxKind.QuestionQuestionEqualsToken,
]);

// Whether an array or object literal is a destructuring assignment target:
// the left of =, the initializer of for-in or for-of, or nested in one.
function isAssignmentTarget(lit) {
  for (let n = lit; ;) {
    const p = n.parent;
    if (!p) return false;
    if (ts.isBinaryExpression(p) && p.operatorToken.kind === ts.SyntaxKind.EqualsToken) {
      if (p.left === n) return true;
      // A default inside a pattern: [x = 1] or { a: x = 1 }.
      if (p.right === n) return false;
    } else if ((ts.isForOfStatement(p) || ts.isForInStatement(p)) && p.initializer === n) return true;
    else if (!(ts.isArrayLiteralExpression(p) || ts.isObjectLiteralExpression(p) || ts.isPropertyAssignment(p)
      || ts.isSpreadElement(p) || ts.isSpreadAssignment(p) || ts.isParenthesizedExpression(p))) return false;
    n = p;
  }
}

// A default value (ESLint's AssignmentPattern): of a parameter, of a binding
// element of a destructuring declaration, or of an element of a destructuring
// assignment ([x = 1] = a, { x = 1 } = o, { a: x = 1 } = o).
function isDefault(n) {
  if (ts.isParameter(n) || ts.isBindingElement(n)) return n.initializer !== undefined;
  if (ts.isShorthandPropertyAssignment(n)) return n.objectAssignmentInitializer !== undefined && isAssignmentTarget(n.parent);
  if (ts.isBinaryExpression(n) && n.operatorToken.kind === ts.SyntaxKind.EqualsToken) {
    const p = n.parent;
    if (ts.isArrayLiteralExpression(p)) return isAssignmentTarget(p);
    if (ts.isPropertyAssignment(p) && p.initializer === n) return isAssignmentTarget(p.parent);
  }
  return false;
}

// A decision point adds one path. The points are those of ESLint's
// complexity rule, classic variant (assumption G4 as DR-108 revised it):
// branches, loops, non-default case clauses, catch clauses, short-circuit
// operators and their assignments, optional chains (each ?.), and default
// values of parameters and destructuring.
function isDecision(n) {
  if (n.questionDotToken !== undefined && (ts.isPropertyAccessExpression(n) || ts.isElementAccessExpression(n) || ts.isCallExpression(n))) return true;
  if (isDefault(n)) return true;
  switch (n.kind) {
    case ts.SyntaxKind.IfStatement:
    case ts.SyntaxKind.ConditionalExpression:
    case ts.SyntaxKind.ForStatement:
    case ts.SyntaxKind.ForInStatement:
    case ts.SyntaxKind.ForOfStatement:
    case ts.SyntaxKind.WhileStatement:
    case ts.SyntaxKind.DoStatement:
    case ts.SyntaxKind.CaseClause:
    case ts.SyntaxKind.CatchClause:
      return true;
    case ts.SyntaxKind.BinaryExpression:
      return logical.has(n.operatorToken.kind);
  }
  return false;
}

function functionName(n, sf) {
  if (n.name) return n.name.getText(sf);
  if (n.kind === ts.SyntaxKind.Constructor) return 'constructor';
  const p = n.parent;
  if (p && (ts.isVariableDeclaration(p) || ts.isPropertyAssignment(p) || ts.isPropertyDeclaration(p)) && p.name) return p.name.getText(sf);
  return '<anonymous>';
}

// Counts operators of a regular expression pattern: alternations and
// quantifiers outside character classes (DR-071).
export function regexOperators(pattern) {
  let ops = 0, inClass = false, prev = '';
  for (let i = 0; i < pattern.length; i++) {
    const c = pattern[i];
    if (c === '\\') { i++; prev = 'x'; continue; }
    if (inClass) { if (c === ']') inClass = false; prev = ']'; continue; }
    if (c === '[') { inClass = true; prev = '['; continue; }
    if (c === '|') ops++;
    else if (c === '*' || c === '+') ops++;
    else if (c === '?') { if (prev !== '(' && prev !== '*' && prev !== '+' && prev !== '?' && prev !== '}') ops++; }
    else if (c === '{' && /^\{\d+(,\d*)?\}/.test(pattern.slice(i))) { ops++; i = pattern.indexOf('}', i); prev = '}'; continue; }
    prev = c;
  }
  return ops;
}

// The pattern text of the argument of RegExp (assumption G5): a string
// literal's cooked text; a template literal or a concatenation is the cooked
// text of its parts, with a const of the same file expanded in place. Parts
// whose value is unknown (parameters, imports, calls) add nothing; an
// argument with no known part has no pattern (null).
function patternOf(expr, consts, seen = new Set()) {
  if (!expr) return null;
  if (ts.isParenthesizedExpression(expr)) return patternOf(expr.expression, consts, seen);
  if (ts.isStringLiteralLike(expr)) return expr.text;
  if (ts.isTemplateExpression(expr)) {
    let text = expr.head.text;
    for (const span of expr.templateSpans) text += (patternOf(span.expression, consts, seen) ?? '') + span.literal.text;
    return text;
  }
  if (ts.isBinaryExpression(expr) && expr.operatorToken.kind === ts.SyntaxKind.PlusToken) {
    const l = patternOf(expr.left, consts, seen), r = patternOf(expr.right, consts, seen);
    return l === null && r === null ? null : (l ?? '') + (r ?? '');
  }
  if (ts.isIdentifier(expr) && consts.has(expr.text) && !seen.has(expr.text)) {
    return patternOf(consts.get(expr.text), consts, new Set([...seen, expr.text]));
  }
  return null;
}

// The initializers of the const declarations of a file, by name.
function constInitializers(sf) {
  const consts = new Map();
  const visit = (n) => {
    if (ts.isVariableDeclaration(n) && ts.isIdentifier(n.name) && n.initializer && ts.isVariableDeclarationList(n.parent)
      && (n.parent.flags & ts.NodeFlags.Const) && !consts.has(n.name.text)) consts.set(n.name.text, n.initializer);
    ts.forEachChild(n, visit);
  };
  visit(sf);
  return consts;
}

// A pattern is structural when it has a group, an alternation or a
// quantifier outside character classes (audit 6).
export function structural(pattern) {
  let inClass = false;
  for (let i = 0; i < pattern.length; i++) {
    const c = pattern[i];
    if (c === '\\') { i++; continue; }
    if (inClass) { if (c === ']') inClass = false; continue; }
    if (c === '[') { inClass = true; continue; }
    if (c === '(') return true;
  }
  return regexOperators(pattern) > 0;
}

function analyzeFile(rel) {
  const text = fs.readFileSync(path.join(root, rel), 'utf8');
  const sf = ts.createSourceFile(rel, text, ts.ScriptTarget.Latest, true, scriptKind(rel));
  const lineOf = (pos) => sf.getLineAndCharacterOfPosition(pos).line + 1;
  const consts = constInitializers(sf);
  const addPattern = (pattern) => {
    out.regex.chars += pattern.length;
    out.regex.operators += regexOperators(pattern);
    if (structural(pattern)) out.regex.structural++;
    out.regex.maxChars = Math.max(out.regex.maxChars, pattern.length);
  };
  const out = {
    path: rel, sloc: 0, functions: [], imports: [],
    regex: { count: 0, chars: 0, operators: 0, structural: 0, maxChars: 0 },
    escapes: { any: 0, as: 0, nonNull: 0, tsComments: 0 },
  };

  // Lines with code and the token stream for clone detection.
  const codeLines = new Set();
  const tokens = [];
  // Tokens come from the parsed tree: a bare scanner splits regular
  // expressions and template strings wrongly.
  const leaves = [];
  const collect = (n) => {
    if (n.kind >= ts.SyntaxKind.FirstJSDocNode && n.kind <= ts.SyntaxKind.LastJSDocNode) return;
    const cs = n.getChildren(sf);
    if (cs.length === 0) { if (n.getEnd() > n.getStart(sf)) leaves.push([n.getStart(sf), n.getEnd()]); return; }
    cs.forEach(collect);
  };
  collect(sf);
  leaves.sort((x, y) => x[0] - y[0]);
  let prev = 0;
  for (const [start, end] of [...leaves, [text.length, text.length]]) {
    const s = ts.createScanner(ts.ScriptTarget.Latest, false, sf.languageVariant, text.slice(prev, start));
    for (let k = s.scan(); k !== ts.SyntaxKind.EndOfFileToken; k = s.scan()) {
      if ((k === ts.SyntaxKind.SingleLineCommentTrivia || k === ts.SyntaxKind.MultiLineCommentTrivia) && /@ts-(ignore|expect-error|nocheck)\b/.test(s.getTokenText())) out.escapes.tsComments++;
    }
    prev = Math.max(prev, end);
    if (start === end) continue;
    for (let l = lineOf(start); l <= lineOf(end - 1); l++) codeLines.add(l);
    tokens.push(text.slice(start, end));
  }
  out.sloc = codeLines.size;

  const units = [];
  // unit is the innermost function; owner the innermost named one, which
  // gets the calls made in the anonymous functions inside it (audit 4).
  const visit = (n, unit, owner) => {
    if (functionKinds.has(n.kind)) {
      const u = { name: functionName(n, sf), start: lineOf(n.getStart(sf)), end: lineOf(n.getEnd()), mccabe: 1, calls: new Set() };
      units.push(u);
      unit = u;
      if (u.name !== '<anonymous>') owner = u;
    } else if (isDecision(n)) {
      unit.mccabe++;
    }
    switch (n.kind) {
      case ts.SyntaxKind.AnyKeyword: out.escapes.any++; break;
      case ts.SyntaxKind.AsExpression:
      case ts.SyntaxKind.TypeAssertionExpression: {
        const t = n.type;
        const isConst = t && ts.isTypeReferenceNode(t) && t.typeName.getText(sf) === 'const';
        if (!isConst) out.escapes.as++;
        break;
      }
      case ts.SyntaxKind.NonNullExpression: out.escapes.nonNull++; break;
      case ts.SyntaxKind.RegularExpressionLiteral: {
        const lit = n.getText(sf);
        const pattern = lit.slice(1, lit.lastIndexOf('/'));
        out.regex.count++;
        addPattern(pattern);
        break;
      }
      case ts.SyntaxKind.NewExpression:
      case ts.SyntaxKind.CallExpression: {
        if (ts.isIdentifier(n.expression) && n.expression.text === 'RegExp') {
          const pattern = patternOf(n.arguments?.[0], consts);
          out.regex.count++;
          if (pattern !== null) addPattern(pattern);
        }
        const callee = !ts.isCallExpression(n) ? null
          : ts.isIdentifier(n.expression) ? n.expression.text
          : ts.isPropertyAccessExpression(n.expression) && n.expression.expression.kind === ts.SyntaxKind.ThisKeyword ? n.expression.name.text
          : null;
        if (callee !== null && owner) owner.calls.add(callee);
        const isRequire = ts.isCallExpression(n) && ts.isIdentifier(n.expression) && n.expression.text === 'require';
        const isImport = ts.isCallExpression(n) && n.expression.kind === ts.SyntaxKind.ImportKeyword;
        if ((isRequire || isImport) && n.arguments[0] && ts.isStringLiteralLike(n.arguments[0])) out.imports.push(n.arguments[0].text);
        break;
      }
      case ts.SyntaxKind.ImportDeclaration:
      case ts.SyntaxKind.ExportDeclaration:
        if (n.moduleSpecifier && ts.isStringLiteralLike(n.moduleSpecifier)) out.imports.push(n.moduleSpecifier.text);
        break;
    }
    ts.forEachChild(n, (c) => visit(c, unit, owner));
  };
  const moduleUnit = { name: '<module>', start: 1, end: lineOf(text.length), mccabe: 1, calls: new Set() };
  visit(sf, moduleUnit, null);
  // Top-level code is a unit of its own only when it branches.
  out.functions = (moduleUnit.mccabe > 1 ? [moduleUnit, ...units] : units).map((u) => ({ ...u, calls: [...u.calls].sort() }));
  out.imports = [...new Set(out.imports.map((s) => resolve(rel, s)).filter((s) => s !== null))].sort();
  return { file: out, tokens };
}

// Exact token clones of at least minCloneTokens tokens (G3): every token in
// a window whose token sequence occurs more than once is duplicated.
export function duplication(streams) {
  const all = [];
  streams.forEach((s, f) => s.forEach((t, i) => all.push({ f, i, t })));
  const seen = new Map();
  const dup = new Set();
  for (const s of streams.keys()) {
    const toks = streams[s];
    for (let i = 0; i + minCloneTokens <= toks.length; i++) {
      const key = toks.slice(i, i + minCloneTokens).join('\u0000');
      const at = seen.get(key);
      if (at === undefined) { seen.set(key, [s, i]); continue; }
      for (const [f, j] of [at, [s, i]]) for (let d = 0; d < minCloneTokens; d++) dup.add(f + ':' + (j + d));
    }
  }
  return { duplicatedTokens: dup.size, tokens: all.length };
}

function main() {
  const result = { entry, files: [], duplication: { duplicatedTokens: 0, tokens: 0 } };
  if (!fs.existsSync(path.join(root, entry))) {
    process.stdout.write(JSON.stringify(result) + '\n');
    return;
  }
  const queue = [entry], seen = new Set([entry]), streams = [];
  while (queue.length) {
    const rel = queue.shift();
    const { file, tokens } = analyzeFile(rel);
    result.files.push(file);
    streams.push(tokens);
    for (const dep of file.imports) if (!seen.has(dep)) { seen.add(dep); queue.push(dep); }
  }
  result.files.sort((a, b) => a.path.localeCompare(b.path));
  result.duplication = duplication(streams);
  process.stdout.write(JSON.stringify(result) + '\n');
}

if (process.argv[1] && path.resolve(process.argv[1]) === path.resolve(new URL(import.meta.url).pathname)) main();
