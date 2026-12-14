// Texto alternativo que se propone al insertar una imagen (revisión KC-02). Corre con `pnpm test`.
import { test } from 'node:test';
import assert from 'node:assert/strict';
import { altText } from './alt.ts';

test('el nombre del archivo, legible', () => {
  assert.equal(altText('diagrama-red_oficina.png'), 'diagrama red oficina');
  assert.equal(altText('imagen-del-rack.jpg'), 'imagen del rack');
});

test('un nombre genérico queda vacío para que se escriba uno', () => {
  for (const name of ['image.png', 'image (1).png', 'IMG_20261201_0931.jpg', 'Screenshot 2026-12-01.png', 'Captura de pantalla.png', 'PXL_2026.jpg', 'DSC0001.JPG']) {
    assert.equal(altText(name), '', name);
  }
});
