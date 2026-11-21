// Oracle server for JSDoc (formal-plan.md 1.3): reads one JSON string per line
// and answers {"accepted": bool}. catharsis throws to reject.
const readline = require('readline');
const catharsis = require('catharsis');

const rl = readline.createInterface({ input: process.stdin, crlfDelay: Infinity });
rl.on('line', (line) => {
  const input = JSON.parse(line);
  let accepted;
  try {
    catharsis.parse(input, { jsdoc: true, useCache: false });
    accepted = true;
  } catch (e) {
    accepted = false;
  }
  process.stdout.write(JSON.stringify({ accepted }) + '\n');
});
