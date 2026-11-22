// Measures how often the words the generator once kept out of identifiers
// appear as names in the jsdoctypeparser fixtures (formal-plan.md 1.5, the
// same sources as appendix C), to set the probability that the generator draws
// one of them as an identifier (assumptions-goal2.md G46).
//
// Usage: node reserved.cjs <jsdoctypeparser checkout at 5166cc4> \
//          <jsdoctypeparser checkout at 7937864> <jsduck-types.txt>
// Then:  python3 -I summarize_reserved.py <this output> > reserved.tsv
// The sources and the parsers are those of measure.cjs: the five fixtures of
// 5166cc4, and "jsduck" (the fixture jsduck-types of 7937864 followed by the
// lines of jsduck-types.txt from fetch-jsduck.sh and extract-jsduck.py),
// parsed by 7937864.
//
// Prints TSV: source, position, word, count. The word "*" counts every name in
// the position, so that each source's share is count(word) / count(*).
//
// A name position is where the generator's identifier() is drawn
// (harness/generator/generate.go): a NAME node (a type name, the owner of a
// member, the base of an application, the operand of typeof), the member name
// of a namepath ("." "#" "~", also after "event:"), the name of external:, a
// segment of a module: path or of an import("...") path, an unquoted record
// key, and the name of an arrow function's parameter. Quoted names are not
// identifiers and are not counted. "function" is not counted in any position:
// the generator never draws it as an identifier (DR-089), and a NAME node
// "function" is the bare function type (FunctionName, stage 35).
const fs = require('fs');
const path = require('path');

const words = ['typeof', 'import', 'new', 'this', 'module', 'external', 'event'];

// checkout loads the parser and the fixtures of a jsdoctypeparser checkout.
function checkout(dir) {
  const repo = path.resolve(dir);
  return {
    parse: require(path.join(repo, 'lib/parsing.js')).parse,
    readFixtureSync: require(path.join(repo, 'tests/utils.js')).readFixtureSync,
  };
}

// readTypesSync reads a file of one braced type expression per line like a
// fixture of jsdoctypeparser.
function readTypesSync(file) {
  return fs.readFileSync(file, 'utf8').trim().split(/\n/).map((line) => ({
    skip: /^\/\//.test(line),
    typeExprStr: line.trim().replace(/^\{(.*)\}$/, '$1'),
  }));
}

function isNode(v) {
  return v && typeof v === 'object' && typeof v.type === 'string';
}

// names calls visit(position, identifier) for each name position in node.
function names(node, visit) {
  switch (node.type) {
    case 'NAME':
      visit('name', node.name);
      break;
    case 'MEMBER':
    case 'INNER_MEMBER':
    case 'INSTANCE_MEMBER':
      // Inside typeof, jsdoctypeparser gives the member name as a NAME node,
      // which is visited as a child.
      if (node.quoteStyle === 'none' && typeof node.name === 'string') visit('member', node.name);
      break;
    case 'EXTERNAL':
      if (node.quoteStyle === 'none') visit('external', node.name);
      break;
    case 'FILE_PATH':
      if (node.quoteStyle === 'none') node.path.split('/').forEach((s) => visit('module', s));
      break;
    case 'IMPORT':
      node.path.string.replace(/^\.\//, '').split('/').forEach((s) => visit('import', s));
      return; // the path is a STRING_VALUE, not a string literal type
    case 'RECORD_ENTRY':
      if (node.quoteStyle === 'none') visit('key', node.key);
      break;
    case 'NAMED_PARAMETER':
      visit('param', node.name);
      break;
  }
  for (const v of Object.values(node)) {
    for (const child of Array.isArray(v) ? v : [v]) {
      if (isNode(child)) names(child, visit);
    }
  }
}

const counts = new Map();
const add = (source, position, word) => {
  const key = `${source}\t${position}\t${word}`;
  counts.set(key, (counts.get(key) || 0) + 1);
};

// countSource counts the names of each fixture entry of source, skipping the
// entries marked to skip, the duplicates, and those parse rejects, as
// measure.cjs does.
function countSource(source, entries, parse) {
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
    names(ast, (position, id) => {
      if (id === 'function') return;
      add(source, position, '*');
      if (words.includes(id)) add(source, position, id);
    });
  }
}

const current = checkout(process.argv[2]);
const jsduckEra = checkout(process.argv[3]);
for (const source of ['catharsis-types', 'closure-library-types', 'definitely-typed-types', 'jsdoc-types', 'typescript-types']) {
  countSource(source, current.readFixtureSync(source), current.parse);
}
countSource('jsduck', [...jsduckEra.readFixtureSync('jsduck-types'), ...readTypesSync(process.argv[4])], jsduckEra.parse);
process.stdout.write('source\tposition\tword\tcount\n');
for (const [key, n] of [...counts].sort()) process.stdout.write(`${key}\t${n}\n`);
