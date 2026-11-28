import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parse } from '../dist/index.js';

test('accepts a name', () => assert.deepEqual(parse('abc'), { name: 'abc' }));
test('rejects empty', () => assert.throws(() => parse('')));
test('accepts a spaced name (wrong)', () => assert.deepEqual(parse('x y'), { name: 'x y' }));
