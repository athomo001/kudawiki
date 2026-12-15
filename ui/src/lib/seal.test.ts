import assert from 'node:assert/strict';
import { test } from 'node:test';
import { handToSeal, takeForSeal } from './seal.ts';

test('lo que pasa al sellado se toma una sola vez', () => {
  const c = { slug: 'legal/contrato', title: 'Contrato', markdown: 'texto' };
  handToSeal(c);
  assert.deepEqual(takeForSeal(), c);
  assert.deepEqual(takeForSeal(), { slug: '', title: '', markdown: '' });
});
