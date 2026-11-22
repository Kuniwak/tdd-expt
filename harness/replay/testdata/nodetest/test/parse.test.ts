import { describe, test } from 'node:test';
import assert from 'node:assert/strict';
import { parse } from '../src/index.ts';

test('accepts a name', () => assert.equal(parse('a'), 'a'));
test('fails on purpose', () => assert.equal(parse('a'), 'b'));
describe('nested', () => {
  test('rejects bad', () => assert.throws(() => parse('bad')));
});
for (const name of ['x', 'y']) {
  test(`accepts ${name}`, () => assert.equal(parse(name), name));
}
