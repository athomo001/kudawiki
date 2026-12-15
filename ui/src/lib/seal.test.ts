import assert from 'node:assert/strict';
import { test } from 'node:test';
import { sealHeld, showHeld, type HeldFile } from './seal.ts';

const held = (n: number, name: string, src = ''): HeldFile => ({ url: `/api/sealed/pending/${n}/file`, file: new File(['x'], name), src });

test('la vista previa muestra las imágenes que todavía no se subieron', () => {
  const files = [held(1, 'a.png', 'data:image/png;base64,AA'), held(2, 'b.pdf')];
  const html = '<img src="/api/sealed/pending/1/file" alt="a"><a href="/api/sealed/pending/2/file">b</a>';
  assert.equal(showHeld(html, files), '<img src="data:image/png;base64,AA" alt="a"><a href="/api/sealed/pending/2/file">b</a>');
});

test('al sellar se suben solo los archivos que el texto usa', async () => {
  const sent: string[] = [];
  const upload = async (f: File) => {
    sent.push(f.name);
    return { id: '', name: f.name, mime: '', url: `/api/sealed/ID/files/${f.name}` };
  };
  const text = '![a](/api/sealed/pending/1/file =50%) y ![a](/api/sealed/pending/1/file), [c](/api/sealed/pending/11/file)';
  const out = await sealHeld(text, [held(1, 'a.png'), held(2, 'borrada.png'), held(11, 'c.pdf')], upload);
  assert.equal(out, '![a](/api/sealed/ID/files/a.png =50%) y ![a](/api/sealed/ID/files/a.png), [c](/api/sealed/ID/files/c.pdf)');
  assert.deepEqual(sent, ['a.png', 'c.pdf']);
});
