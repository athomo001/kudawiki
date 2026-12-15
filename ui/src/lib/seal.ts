// Lo escrito en el editor pasa al formulario de sellar solo en memoria: ni localStorage ni el
// historial del navegador (SPEC §6). Se toma una sola vez.
type Content = { slug: string; title: string; markdown: string };
const empty: Content = { slug: '', title: '', markdown: '' };
let pending = empty;

export function handToSeal(c: Content) {
  pending = c;
}

export function takeForSeal(): Content {
  const c = pending;
  pending = empty;
  return c;
}
