// Oracle server for JSDoc (formal-plan.md 1.3). Protocol: see ../PROTOCOL.md.
// Like jsdoc 4.0.4 (lib/jsdoc/tag/type.js), any exception from catharsis.parse
// means the type expression is invalid: catharsis throws a SyntaxError, and on
// some malformed inputs a TypeError of its own (DR-087).
const readline = require('readline');
const catharsis = require('catharsis');

const rl = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
rl.on('line', (line) => {
  const input = JSON.parse(line);
  let res;
  try {
    catharsis.parse(input, { jsdoc: true, useCache: false });
    res = { input, accepted: true };
  } catch (e) {
    res = { input, accepted: false };
  }
  process.stdout.write(JSON.stringify(res) + '\n');
});
