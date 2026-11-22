// Measures the nesting depth and size of the type expressions in the
// jsdoctypeparser fixtures (formal-plan.md 1.5 requirement 5, appendix C).
// Usage: node measure.cjs <jsdoctypeparser checkout at 5166cc4>
// Prints TSV: source, input, depth, size.
//
// Size is the number of AST nodes and depth the number of nodes on the longest
// root-to-leaf path, both in jsdoctypeparser's permissive AST, except that a
// chain of binary unions (or intersections) counts as one n-ary node and a
// namepath (a chain of member nodes) adds no depth. jsdoctypeparser nests
// "a | b | c" as UNION(UNION(a, b), c), which would otherwise make the depth
// grow with the number of union members.
const path = require('path');

const chains = { UNION: ['left', 'right'], INTERSECTION: ['left', 'right'] };
const memberTypes = new Set(['MEMBER', 'INNER_MEMBER', 'INSTANCE_MEMBER']);

function isNode(v) {
  return v && typeof v === 'object' && typeof v.type === 'string';
}

// measure returns the size and depth of node; merged is true when node is a
// link of its parent's chain, which then contributes neither size nor depth.
function measure(node, merged) {
  let size = merged ? 0 : 1;
  let depth = 0;
  for (const [key, v] of Object.entries(node)) {
    for (const child of Array.isArray(v) ? v : [v]) {
      if (!isNode(child)) continue;
      const sameChain = child.type === node.type && (chains[node.type] || []).includes(key);
      const namepath = memberTypes.has(node.type) && key === 'owner';
      const m = measure(child, sameChain);
      size += m.size;
      depth = Math.max(depth, sameChain || namepath ? m.depth - 1 : m.depth);
    }
  }
  return { size, depth: depth + 1 };
}

// checkout loads the parser and the fixtures of a jsdoctypeparser checkout.
function checkout(dir) {
  const repo = path.resolve(dir);
  return {
    parse: require(path.join(repo, 'lib/parsing.js')).parse,
    readFixtureSync: require(path.join(repo, 'tests/utils.js')).readFixtureSync,
  };
}

const tsvField = (s) => s.replace(/[\t\n\r\\]/g, (c) => ({ '\t': '\\t', '\n': '\\n', '\r': '\\r', '\\': '\\\\' })[c]);

// writeSource writes a row for each fixture entry of source, skipping the
// entries marked to skip, the duplicates, and those parse rejects.
function writeSource(source, entries, parse) {
  const seen = new Set();
  for (const { skip, typeExprStr } of entries) {
    if (skip || seen.has(typeExprStr)) continue;
    seen.add(typeExprStr);
    let ast;
    try {
      ast = parse(typeExprStr);
    } catch (e) {
      continue;
    }
    const { depth, size } = measure(ast, false);
    process.stdout.write(`${source}\t${tsvField(typeExprStr)}\t${depth}\t${size}\n`);
  }
}

const sources = ['catharsis-types', 'closure-library-types', 'definitely-typed-types', 'jsdoc-types', 'typescript-types'];
const current = checkout(process.argv[2]);
process.stdout.write('source\tinput\tdepth\tsize\n');
for (const source of sources) {
  writeSource(source, current.readFixtureSync(source), current.parse);
}
