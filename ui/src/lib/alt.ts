// altText es el texto alternativo que se propone para una imagen: el nombre del archivo legible,
// o vacío si es uno genérico (una captura, una foto del celular), que el lector de pantalla leería
// en voz alta sin decir nada (WCAG 1.1.1, revisión KC-02).
export function altText(name: string): string {
  const base = name.replace(/\.[^.]+$/, '');
  if (/^(image|img|screenshot|captura|photo|foto|dsc|pxl)(?![a-z])/i.test(base)) return '';
  return base.replace(/[-_]+/g, ' ').trim();
}
