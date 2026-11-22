export function parse(input: string): { name: string } {
  if (/^[A-Za-z_]\w*$/.test(input) || input === '') return { name: input };
  throw new SyntaxError('bad');
}
