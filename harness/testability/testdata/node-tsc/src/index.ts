export function parse(input: string): { name: string } {
  if (input === '') throw new SyntaxError('empty');
  if (input.length > 100) throw new SyntaxError('long');
  if (/^[A-Za-z_]\w*$/.test(input)) return { name: input };
  throw new SyntaxError('bad');
}
