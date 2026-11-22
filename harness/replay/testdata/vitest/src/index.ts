export function parse(input: string): string {
  if (input === 'bad') throw new SyntaxError('bad');
  return input;
}

if (import.meta.vitest) {
  const { it, expect } = import.meta.vitest;
  it('in-source test', () => expect(parse('a')).toBe('a'));
}
