// Oracle server for JSDoc (formal-plan.md 1.3). Protocol: see ../PROTOCOL.md.
// catharsis throws a SyntaxError to reject; any other exception is a failure.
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
    res = e.name === 'SyntaxError' ? { input, accepted: false } : { input, error: String(e) };
  }
  process.stdout.write(JSON.stringify(res) + '\n');
});
