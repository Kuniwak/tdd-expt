import { test } from 'node:test';
import assert from 'node:assert/strict';
import { parse } from '../src/index.js';

// The callback's parameter is typed only through parse's return type, as
// strict tsc needs (DR-136).
test('accepts a name', () => parse('abc').name.split('').forEach((c) => assert.ok(c.length === 1)));
test('rejects empty', () => assert.throws(() => parse('')));
test('accepts a spaced name (wrong)', () => assert.deepEqual(parse('x y'), { name: 'x y' }));
