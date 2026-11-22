export function parse(input: string): string {
  if (input === 'bad') throw new SyntaxError('bad');
  return input;
}
