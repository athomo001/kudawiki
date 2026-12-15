// Flujos principales de punta a punta (SPEC §17): iniciar sesión, escribir y leer, el editor
// visual bajo la CSP estricta, mover arrastrando en el árbol, buscar, y que un lector no edite
// ni otra área se vea. Cada prueba siembra lo suyo con rutas propias.
import { test, expect, request, type Page } from '@playwright/test';
import { BASE_URL, PASSWORD, authFile } from './env.ts';

const as = (key: string) => test.use({ storageState: authFile(key) });

// Las violaciones de la CSP salen como errores de consola: ninguna pantalla debe tenerlas (§14.5).
function watchCSP(page: Page) {
  const errors: string[] = [];
  page.on('console', (m) => {
    if (m.type() === 'error' && /Content Security Policy|Refused to/i.test(m.text())) errors.push(m.text());
  });
  return errors;
}

// Una página creada por la API con la sesión de quien la escribe (la CSRF pide el Origin).
async function seed(key: string, slug: string, title: string, markdown: string) {
  const api = await request.newContext({ baseURL: BASE_URL, storageState: authFile(key), extraHTTPHeaders: { Origin: BASE_URL } });
  const r = await api.put(`/api/w/ti/pages/${slug}`, { data: { title, markdown, base_revision: 0 } });
  expect(r.status(), await r.text()).toBe(204);
  await api.dispose();
}

test.describe('inicio de sesión', () => {
  test('una contraseña mala no entra; la buena lleva directo a la única área', async ({ page }) => {
    await page.goto('/');
    await page.getByLabel('Correo').fill('editor@e2e.test');
    await page.getByLabel('Contraseña').fill('no-es-la-clave-123');
    await page.getByRole('button', { name: 'Iniciar sesión' }).click();
    await expect(page.getByRole('alert')).toBeVisible();
    await page.getByLabel('Contraseña').fill(PASSWORD);
    await page.getByRole('button', { name: 'Iniciar sesión' }).click();
    await expect(page).toHaveURL(/\/w\/ti/);
  });
});

test.describe('editora', () => {
  as('editor');

  test('escribe una página en el editor y se lee publicada', async ({ page }) => {
    const csp = watchCSP(page);
    await page.goto('/w/ti/new');
    await page.getByLabel('Título').fill('Guía de VPN');
    await page.getByLabel('Ruta').fill('e2e/vpn');
    await page.locator('.editor-source .cm-content').fill('# Guía\n\nConectarse con **WireGuard**.');
    await page.getByRole('button', { name: 'Guardar', exact: true }).click();
    await expect(page).toHaveURL(/\/w\/ti\/p\/e2e\/vpn$/);
    await expect(page.locator('strong', { hasText: 'WireGuard' })).toBeVisible();
    expect(csp).toEqual([]);
  });

  test('insertar desde la guía con algo seleccionado le aplica la regla, no lo borra', async ({ page }) => {
    const csp = watchCSP(page);
    const img = '![](/api/w/ti/media/01M9WTJP65K8KFHM0404N6DKXG)';
    const insert = async (what: string) => {
      await page.getByRole('button', { name: 'Guía de Markdown' }).click();
      await page.getByRole('button', { name: `Insertar: ${what}` }).first().click();
    };
    await page.goto('/w/ti/new');
    const source = page.locator('.editor-source .cm-content');
    // Se vacía antes: al reemplazar texto con color, Chrome copia su estilo en línea y la CSP lo avisa.
    const write = async (text: string) => {
      await source.press('ControlOrMeta+a');
      await source.press('Delete');
      await source.fill(text);
    };
    await write(img);
    await source.press('ControlOrMeta+a');
    await insert('Imagen centrada');
    await expect(source).toHaveText(`${img.slice(0, -1)} =25%){.align-center}`);
    await source.press('ControlOrMeta+z');
    await expect(source).toHaveText(img);

    // "Insertar bloque" de la barra usa los mismos ejemplos.
    await write('Reiniciar el equipo');
    await source.press('ControlOrMeta+a');
    await page.getByRole('button', { name: 'Insertar bloque' }).click();
    await page.getByRole('button', { name: 'Sección desplegable' }).click();
    await expect(source).toContainText(':::details Más informaciónReiniciar el equipo:::');

    // En el modo visual, lo mismo.
    const modes = page.locator('.mode-switch');
    for (const [text, what, want] of [
      ['Hola equipo', 'Negrita', '**Hola equipo**'],
      [img, 'Imagen centrada', `${img.slice(0, -1)} =25%){.align-center}`],
    ] as const) {
      await write(text);
      await modes.getByRole('button', { name: 'Visual' }).click();
      const visual = page.locator('.visual-host [contenteditable="true"]').first();
      await visual.click();
      await visual.press('ControlOrMeta+a');
      await insert(what);
      await modes.getByRole('button', { name: 'Markdown' }).click();
      await expect(source).toHaveText(want);
    }
    expect(csp).toEqual([]);
  });

  test('sellar desde el editor lleva lo escrito y no deja el borrador sin cifrar', async ({ page }) => {
    await page.goto('/w/ti/new');
    await page.getByLabel('Título').fill('Contrato');
    await page.getByLabel('Ruta').fill('e2e/sellado');
    const draft = page.waitForResponse((r) => r.request().method() === 'PUT' && r.url().endsWith('/drafts/e2e/sellado'), { timeout: 20_000 });
    await page.locator('.editor-source .cm-content').fill('Texto reservado.');
    expect((await draft).ok()).toBe(true);
    await page.getByRole('button', { name: 'Sellar documento' }).click();
    const dialog = page.getByRole('dialog', { name: 'Sellar documento' });
    await expect(dialog.getByLabel('Ruta')).toHaveValue('e2e/sellado');
    await expect(dialog.locator('.sealed-path')).toContainText('ti / Sellados /');
    await dialog.getByLabel('Contraseña del documento').fill('una-clave-larga-e2e');
    await dialog.getByLabel('Repite la contraseña').fill('una-clave-larga-e2e');
    // Sin aceptar que la contraseña no se recupera, no se sella.
    await dialog.getByRole('button', { name: 'Sellar', exact: true }).click();
    await expect(page).toHaveURL(/\/w\/ti\/new$/);
    await dialog.getByLabel('Entiendo que sin la contraseña').check();
    await dialog.getByRole('button', { name: 'Sellar', exact: true }).click();
    await expect(page).toHaveURL(/\/w\/ti\/sealed\/(?!new)/);
    expect((await page.request.get('/api/w/ti/drafts/e2e/sellado')).status()).toBe(404);
    await expect(page.getByText('Texto reservado.')).toBeVisible();
  });

  test('los sellados tienen su sección con carpetas, y el de la sesión abre sin contraseña', async ({ page, browser }) => {
    const csp = watchCSP(page);
    await page.goto('/w/ti/sealed/new');
    const uploads: string[] = [];
    page.on('request', (r) => /\/(media|files|pending\/.*)$/.test(r.url()) && uploads.push(new URL(r.url()).pathname));
    await page.getByLabel('Título').fill('Router');
    const source = page.locator('.editor-source .cm-content');
    await source.fill('Nota privada.\n\n');
    await source.press('Control+End');
    // La imagen se ve antes de sellar, en los dos modos, sin salir del navegador.
    const png = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAYAAAAfFcSJAAAADUlEQVR42mNk+M9QDwADhgGAWjR9awAAAABJRU5ErkJggg==', 'base64');
    await page.locator('input[type=file]').setInputFiles({ name: 'plano.png', mimeType: 'image/png', buffer: png });
    await expect(page.locator('.editor-preview img')).toHaveAttribute('src', /^data:image\/png/);
    await page.locator('.mode-switch').getByRole('button', { name: 'Visual' }).click();
    await expect(page.locator('.editor-visual .ProseMirror img[alt="plano"]')).toHaveAttribute('src', /^data:image\/png/);
    await page.locator('.mode-switch').getByRole('button', { name: 'Markdown' }).click();
    await expect(source).toContainText('/api/sealed/pending/');
    expect(uploads).toEqual([]);

    await page.getByRole('button', { name: 'Sellar', exact: true }).click();
    const dialog = page.getByRole('dialog', { name: 'Sellar documento' });
    await expect(dialog.getByLabel('Ruta')).toHaveValue('router');
    await dialog.getByLabel('Ruta').fill('privado/claves/router');
    await dialog.getByLabel('Con mi sesión abierta').check();
    await expect(dialog.getByText('pierdes el documento para siempre')).toBeHidden();
    await dialog.getByRole('button', { name: 'Sellar', exact: true }).click();
    await expect(page.locator('.article')).toContainText('Nota privada.');
    const image = page.locator('.article img');
    await expect(image).toHaveAttribute('src', /^\/api\/sealed\/[0-9A-Z]{26}\/files\//);
    await expect.poll(() => image.evaluate((i: HTMLImageElement) => i.naturalWidth)).toBeGreaterThan(0);
    expect(uploads.filter((u) => u.startsWith('/api/w/'))).toEqual([]);

    // Editarlo abre el mismo editor, con la vista previa.
    await page.getByRole('link', { name: 'Editar' }).click();
    await expect(page).toHaveURL(/\/sealed\/[0-9A-Z]{26}\/edit$/);
    await source.press('Control+Home');
    await page.keyboard.type('Cambio. ');
    await expect(page.locator('.editor-preview')).toContainText('Cambio. Nota privada.');
    await page.getByRole('button', { name: 'Guardar', exact: true }).click();
    await expect(page.locator('.article')).toContainText('Cambio. Nota privada.');

    // Desde el inicio: las carpetas cerradas, se abren y llevan al documento.
    await page.goto('/w/ti');
    const section = page.getByRole('region', { name: 'Sellados' });
    await section.getByRole('button', { name: 'privado' }).click();
    await section.getByRole('button', { name: 'claves' }).click();
    await section.getByRole('link', { name: 'router' }).click();
    await expect(page.getByText('Nota privada.')).toBeVisible();
    expect(csp).toEqual([]);

    // Ni el superadmin sabe que existe.
    const id = page.url().split('/').pop();
    const other = await (await browser.newContext({ storageState: authFile('super'), baseURL: BASE_URL })).newPage();
    expect((await other.request.get(`/api/sealed/${id}`)).status()).toBe(404);
    await other.goto(`/sealed/${id}`);
    await expect(other.getByRole('heading', { level: 1 })).toBeVisible();
    await expect(other.getByText('Nota privada.')).toHaveCount(0);
    await other.context().close();
  });

  test('si el servidor rechaza un archivo no se sella nada a medias, y el texto sigue en el editor', async ({ page }) => {
    await page.goto('/w/ti/sealed/new');
    await page.getByLabel('Título').fill('Rechazado');
    const source = page.locator('.editor-source .cm-content');
    await source.fill('Texto que no se pierde.\n\n');
    await source.press('Control+End');
    await page.locator('input[type=file]').setInputFiles({ name: 'malo.html', mimeType: 'text/html', buffer: Buffer.from('<html></html>') });
    await expect(source).toContainText('malo.html');
    await page.getByRole('button', { name: 'Sellar', exact: true }).click();
    const dialog = page.getByRole('dialog', { name: 'Sellar documento' });
    await dialog.getByLabel('Con mi sesión abierta').check();
    await dialog.getByRole('button', { name: 'Sellar', exact: true }).click();
    await expect(dialog.getByRole('alert')).toContainText('malo.html');
    await expect(source).toContainText('Texto que no se pierde.');
    expect(await (await page.request.get('/api/w/ti/sealed')).text()).not.toContain('rechazado');
  });

  test('el modo visual funciona bajo la CSP y vuelve a Markdown sin perder nada', async ({ page }) => {
    const csp = watchCSP(page);
    await page.goto('/w/ti/new');
    await page.getByLabel('Título').fill('Visual');
    await page.getByLabel('Ruta').fill('e2e/visual');
    const modes = page.locator('.mode-switch');
    await modes.getByRole('button', { name: 'Visual' }).click();
    const prose = page.locator('.editor-visual .ProseMirror');
    await expect(prose).toBeVisible();
    await prose.click();
    await page.keyboard.type('Hola desde el modo visual');
    // De vuelta a Markdown: queda guardado así en el perfil para las otras pruebas.
    await modes.getByRole('button', { name: 'Markdown' }).click();
    await expect(page.locator('.editor-source .cm-content')).toContainText('Hola desde el modo visual');
    await page.getByRole('button', { name: 'Guardar', exact: true }).click();
    await expect(page).toHaveURL(/\/w\/ti\/p\/e2e\/visual$/);
    await expect(page.getByText('Hola desde el modo visual')).toBeVisible();
    expect(csp).toEqual([]);
  });

  test('arrastrar en el árbol mueve la página después de confirmar, con los enlaces a reescribir', async ({ page }) => {
    await seed('editor', 'redes', 'Redes', 'Carpeta de redes.');
    await seed('editor', 'firewall', 'Firewall', 'Reglas.');
    await seed('editor', 'indice', 'Índice', 'Ver [[firewall]].');
    await page.goto('/w/ti/p/indice');
    const tree = page.locator('.sidebar .tree').first();
    await tree.getByRole('link', { name: 'Firewall' }).dragTo(tree.getByRole('link', { name: 'Redes' }));
    const dialog = page.getByRole('dialog');
    await expect(dialog).toContainText('redes/firewall');
    await expect(dialog.getByRole('listitem').filter({ hasText: 'Índice' })).toBeVisible();
    await dialog.getByRole('button', { name: 'Mover' }).click();
    await expect(tree.locator('a[href="/w/ti/p/redes/firewall"]')).toBeVisible();
    // El enlace de Índice se reescribió: ya no está roto.
    await page.reload();
    await expect(page.locator('a[href="/w/ti/p/redes/firewall"]').last()).toBeVisible();
  });

  test('un diagrama Mermaid se dibuja', async ({ page }) => {
    await seed('editor', 'e2e/diagrama', 'Diagrama', '```mermaid\nflowchart LR\n  A[Equipo] --> B[Intranet]\n```');
    await page.goto('/w/ti/p/e2e/diagrama');
    await expect(page.frameLocator('.mermaid-frame').locator('#out svg')).toContainText('Intranet');
  });

  test('la búsqueda encuentra lo del área', async ({ page }) => {
    await seed('editor', 'e2e/buscable', 'Página buscable', 'Contiene la palabra zarzamoraunica.');
    await page.goto('/w/ti');
    await page.getByRole('button', { name: /Buscar en TI/ }).click();
    const box = page.getByRole('dialog', { name: 'Buscar en TI' });
    await box.getByPlaceholder('Buscar en el área…').fill('zarzamoraunica');
    // Las sugerencias del diálogo, y Enter abre la primera.
    await expect(box.getByRole('option').filter({ hasText: 'Página buscable' })).toBeVisible();
    await page.keyboard.press('Enter');
    await expect(page).toHaveURL(/\/w\/ti\/p\/e2e\/buscable$/);
  });
});

test.describe('lector', () => {
  as('lector');

  test('lee pero no edita', async ({ page }) => {
    await seed('editor', 'e2e/para-leer', 'Para leer', 'Texto para el lector.');
    await page.goto('/w/ti/p/e2e/para-leer');
    await expect(page.getByText('Texto para el lector.')).toBeVisible();
    await expect(page.locator('a[href="/w/ti/edit/e2e/para-leer"]')).toHaveCount(0);
    const r = await page.request.put('/api/w/ti/pages/e2e/para-leer', {
      headers: { Origin: BASE_URL },
      data: { title: 'x', markdown: 'x', base_revision: 1 },
    });
    expect(r.status()).toBe(404); // ni 403: el 404 uniforme (§3.3)
  });
});

test.describe('otra área', () => {
  as('finanzas');

  test('TI no existe para quien no es miembro: ni la pantalla, ni la API, ni la búsqueda', async ({ page }) => {
    await seed('editor', 'e2e/secreto', 'Plan secreto', 'Contiene la palabra frambuesaoculta.');
    await page.goto('/w/ti');
    await expect(page.getByRole('heading', { name: 'No encontramos esta página' })).toBeVisible();
    await expect(page.getByText('Plan secreto')).toHaveCount(0);
    for (const path of ['/api/w/ti/tree', '/api/w/ti/pages/e2e/secreto', '/api/w/ti/search?q=frambuesaoculta']) {
      expect((await page.request.get(path)).status(), path).toBe(404);
    }
    const mine = await page.request.get('/api/w/finanzas/search?q=frambuesaoculta');
    expect(await mine.text()).not.toContain('secreto');
  });
});
