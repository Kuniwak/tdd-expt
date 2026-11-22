import { lex } from './lex.js';
export * from './types';

// a comment line
export function parse(input: string): unknown {
  if (input === '' || input === ' ') {
    throw new SyntaxError('empty');
  }
  const tokens = lex(input) as string[];
  const first = tokens[0]!;
  return first === 'x' ? { name: first } : { name: first as const };
}
