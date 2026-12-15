import type { Upload } from './api';

// Archivos que se adjuntan antes de sellar (SPEC §6.1): la llave del documento todavía no existe, y
// subirlos al área los dejaría sin cifrar. Esperan en la memoria de esta pestaña, con una
// dirección provisoria en el Markdown, y se suben ya cifrados al sellar.
export type HeldFile = { url: string; file: File; src: string };

let held = 0;

export async function holdFile(file: File): Promise<HeldFile> {
  // Para verla antes de sellar, la imagen va como data: (la CSP no deja blob:, §14.5).
  const src = file.type.startsWith('image/') ? await dataURL(file) : '';
  return { url: `/api/sealed/pending/${++held}/file`, file, src };
}

function dataURL(file: File): Promise<string> {
  return new Promise((resolve, reject) => {
    const r = new FileReader();
    r.onload = () => resolve(r.result as string);
    r.onerror = () => reject(r.error);
    r.readAsDataURL(file);
  });
}

// showHeld pone en la vista previa las imágenes que el servidor todavía no tiene.
export function showHeld(html: string, files: HeldFile[]): string {
  return files.reduce((out, f) => (f.src ? out.replaceAll(`src="${f.url}"`, `src="${f.src}"`) : out), html);
}

// sealHeld sube los archivos que el texto todavía usa y devuelve el texto con sus direcciones.
export async function sealHeld(markdown: string, files: HeldFile[], upload: (file: File) => Promise<Upload>): Promise<string> {
  for (const f of files) {
    if (markdown.includes(f.url)) markdown = markdown.replaceAll(f.url, (await upload(f.file)).url);
  }
  return markdown;
}
