import { describe, test, expect } from 'vitest';
import { parse } from '../src/index';

test('accepts a name', () => expect(parse('a')).toBe('a'));
test('fails on purpose', () => expect(parse('a')).toBe('b'));
describe('nested', () => {
  test('rejects bad', () => expect(() => parse('bad')).toThrow());
});
test.each(['x', 'y'])('accepts %s', (name) => expect(parse(name)).toBe(name));
test.skip('skipped on purpose', () => expect(1).toBe(2));
test.todo('to do');
