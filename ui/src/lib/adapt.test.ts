import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import { test } from 'node:test';
import { adapt } from './adapt.ts';

const es = JSON.parse(readFileSync(new URL('./i18n/es.json', import.meta.url), 'utf8')) as Record<string, string>;
const run = (row: string, sel: string) => adapt(row, es[`mdguide.${row}.code`] ?? '', sel).text;

const url = '/api/w/cdc/media/01M9WTJP65K8KFHM0404N6DKXG';
const img = `![](${url})`;

test('la regla de imagen se aplica a la imagen elegida, sin perder su dirección', () => {
  assert.equal(run('image_center', img), `![](${url} =25%){.align-center}`);
  assert.equal(run('image_left', img), `![](${url} =30%){.align-left}`);
  assert.equal(run('image_size', `![Plano](${url} =25%){.align-center}`), `![Plano](${url} =480x){.align-center}`);
  assert.equal(run('image', img), img);
  assert.equal(run('image_row', `![a](/a =50%){.align-left}\n\n![b](/b)`), '![a](/a =300x) ![b](/b =300x)');
  assert.equal(run('image_row', img), `![](${url} =300x) ![Dos](url-dos =300x)`);
  assert.equal(run('image_center', url), `![Logo](${url} =25%){.align-center}`);
  assert.equal(run('image_center', 'Mapa'), '![Mapa](url-de-la-imagen =25%){.align-center}');
});

test('las marcas envuelven lo elegido, línea por línea y dentro de la lista', () => {
  assert.equal(run('bold', 'hola'), '**hola**');
  assert.equal(run('bold', '- uno\n- dos\n\nfin'), '- **uno**\n- **dos**\n\n**fin**');
  assert.equal(run('secret', 'clave'), '[[secret:clave]]');
  assert.equal(run('secret', 'a\nb'), ':::secret\na\nb\n:::');
  assert.equal(run('code', 'a\nb'), '```\na\nb\n```');
});

test('la estructura cambia de tipo sin duplicar marcas', () => {
  assert.equal(run('h3', '## Red'), '### Red');
  assert.equal(run('ul', 'uno\ndos'), '- uno\n- dos');
  assert.equal(run('ol', '- uno\n- dos'), '1. uno\n2. dos');
  assert.equal(run('task', '1. uno'), '- [ ] uno');
  assert.equal(run('callout', 'a\n\nb'), '> [!NOTE]\n> a\n>\n> b');
  assert.equal(run('table', 'Equipo\tIP\nvpn\t10.0.0.1'), '| Equipo | IP |\n| --- | --- |\n| vpn | 10.0.0.1 |');
  assert.equal(run('codeblock', '```\nx\n```'), '````\n```\nx\n```\n````');
});

test('enlaces', () => {
  assert.equal(run('link', 'Manual'), '[Manual](https://ejemplo.cl)');
  assert.equal(run('link', 'https://a.cl/x'), '[Texto](https://a.cl/x)');
  assert.equal(run('wikilink_text', '[[redes/lan]]'), '[[redes/lan|la guía de la VPN]]');
  assert.equal(run('wikilink_text', 'la VPN'), '[[redes/vpn|la VPN]]');
});

// Recorre la guía entera, también las reglas que se agreguen después.
test('ninguna regla borra lo elegido', () => {
  const rows = Object.keys(es).flatMap((k) => k.match(/^mdguide\.(\w+)\.code$/)?.[1] ?? []);
  assert.ok(rows.length > 25);
  for (const row of rows) {
    assert.ok(run(row, img).includes(url), row);
    for (const word of ['cos$&to', 'fin']) assert.ok(run(row, 'cos$&to\nfin').includes(word), row);
  }
});
