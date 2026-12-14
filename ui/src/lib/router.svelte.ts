// Router mínimo por URL (SPEC §15): sin dependencias, con el historial del navegador.
import { tick } from 'svelte';

let path = $state(location.pathname);
let query = $state(location.search);
let hash = $state(location.hash);

function sync() {
  path = location.pathname;
  query = location.search;
  hash = location.hash;
}

addEventListener('popstate', sync);
addEventListener('hashchange', () => {
  sync();
  scrollToHeading(location.hash);
});

// Los títulos de una página llevan el id con prefijo para no chocar con los de la interfaz
// (revisión KW-07): #instalacion apunta a h-instalacion, y el navegador no lo encuentra solo.
// Mismo valor que wiki.HeadingIDPrefix.
export const HEADING_ID_PREFIX = 'h-';

// Sin prefijo solo quedan los ids de la interfaz (#read-confirm) y las notas al pie: el autor no
// puede generar uno.
export function scrollToHeading(anchor: string) {
  const id = decodeURIComponent(anchor.replace(/^#/, ''));
  if (id) (document.getElementById(HEADING_ID_PREFIX + id) ?? document.getElementById(id))?.scrollIntoView();
}

// Los enlaces internos (<a href="/…">) navegan sin recargar.
addEventListener('click', (e) => {
  const a = (e.target as Element).closest('a');
  if (!a || a.origin !== location.origin || a.target || e.metaKey || e.ctrlKey || e.shiftKey || e.button !== 0) return;
  if (a.hash && a.pathname === location.pathname) return; // ancla en la misma página: la resuelve el navegador
  e.preventDefault();
  navigate(a.pathname + a.search + a.hash);
});

export const route = {
  get path() {
    return path;
  },
  get query() {
    return query;
  },
  // El ancla: p. ej. la sección de un resultado de búsqueda (SPEC §9.4).
  get hash() {
    return hash;
  },
};

// replace: para corregir la URL sin agregar una entrada al historial (p. ej. tras un alias).
export function navigate(to: string, { replace = false } = {}) {
  if (to === location.pathname + location.search + location.hash) return;
  history[replace ? 'replaceState' : 'pushState'](null, '', to);
  sync();
  // El foco va al contenido nuevo: si se queda en el enlace del menú, el lector de pantalla no
  // anuncia que cambió la página (WCAG 2.4.3, revisión KC-01). Corregir la URL no mueve nada.
  if (!replace) tick().then(() => document.getElementById('contenido')?.focus({ preventScroll: true }));
}
