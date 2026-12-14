// Correcciones de la revisión de código del 2026-12-14 que solo se ven en el navegador
// (spec/revision-codigo-2026-12-14.md): accesibilidad con teclado, menú en el celular, borradores
// y lo que queda en el navegador al salir.
import { test, expect, request } from '@playwright/test';
import { BASE_URL, PASSWORD, authFile } from './env.ts';

test.beforeAll(async () => {
  const api = await request.newContext({ baseURL: BASE_URL, storageState: authFile('editor'), extraHTTPHeaders: { Origin: BASE_URL } });
  const r = await api.put('/api/w/ti/pages/revision', { data: { title: 'Revisión', markdown: '## Pasos\n\nTexto.', base_revision: 0 } });
  expect([204, 409]).toContain(r.status());
  await api.dispose();
});

test.describe('editora', () => {
  test.use({ storageState: authFile('editor') });

  test('KC-01: el primer Tab salta al contenido y navegar deja el foco en él', async ({ page }) => {
    await page.goto('/w/ti');
    await page.keyboard.press('Tab');
    await expect(page.getByRole('link', { name: 'Saltar al contenido' })).toBeFocused();
    await page.keyboard.press('Enter');
    await expect(page.locator('main')).toBeFocused();
    await page.getByRole('navigation', { name: 'Páginas del área' }).getByRole('link', { name: 'Revisión' }).click();
    await expect(page.getByRole('heading', { level: 1, name: 'Revisión' })).toBeVisible();
    await expect(page.locator('main')).toBeFocused();
  });

  test('KW-07: el ancla del índice lleva al título aunque su id tenga prefijo', async ({ page }) => {
    await page.goto('/w/ti/p/revision#pasos');
    await expect(page.locator('h2#h-pasos')).toBeInViewport();
  });

  test('KU-01: en el celular el menú va cerrado y se abre con su botón', async ({ page }) => {
    await page.setViewportSize({ width: 390, height: 800 });
    await page.goto('/w/ti/p/revision');
    const menu = page.getByRole('navigation', { name: 'Páginas del área' });
    const toggle = page.getByRole('button', { name: 'Menú del área' });
    await expect(menu).toBeHidden();
    await toggle.click();
    await expect(toggle).toHaveAttribute('aria-expanded', 'true');
    await expect(menu).toBeVisible();
    await page.keyboard.press('Escape');
    await expect(menu).toBeHidden();
  });

  test('KQ-08: si no se sabe si hay borrador, el autoguardado no lo pisa', async ({ page }) => {
    const puts: string[] = [];
    await page.route('**/api/w/ti/drafts/**', (route) => {
      if (route.request().method() === 'PUT') puts.push(route.request().url());
      return route.fulfill({ status: 500, body: '{"error":{"code":"internal"}}' });
    });
    await page.goto('/w/ti/edit/revision');
    await expect(page.getByRole('alert').filter({ hasText: 'autoguardado queda en pausa' })).toBeVisible();
    await page.locator('.editor-source .cm-content').click();
    await page.keyboard.type(' cambio');
    await page.waitForTimeout(11_000); // una vuelta del autoguardado (10 s)
    expect(puts).toEqual([]);
  });
});

test('KC-05: al cerrar sesión no queda la última área en el navegador', async ({ page }) => {
  await page.goto('/');
  await page.getByLabel('Correo').fill('editor@e2e.test');
  await page.getByLabel('Contraseña').fill(PASSWORD);
  await page.getByRole('button', { name: 'Iniciar sesión' }).click();
  await expect(page).toHaveURL(/\/w\/ti/);
  await expect.poll(() => page.evaluate(() => localStorage.getItem('kw.last_area'))).toBe('ti');
  await page.getByRole('button', { name: 'Menú de usuario' }).click();
  await page.getByRole('button', { name: 'Cerrar sesión' }).click();
  await expect(page.getByRole('button', { name: 'Iniciar sesión' })).toBeVisible();
  expect(await page.evaluate(() => localStorage.getItem('kw.last_area'))).toBeNull();
});
