import { test } from 'vitest';
import { strict as assert } from 'node:assert';
import { parse } from '../src/index.ts';

test('accepts a name', () => assert.deepEqual(parse('abc'), { name: 'abc' }));
test('rejects empty', () => assert.throws(() => parse('')));
test('accepts a spaced name (wrong)', () => assert.deepEqual(parse('x y'), { name: 'x y' }));
