// "Insertar" con algo seleccionado (SPEC §4.2): el ejemplo de la guía se adecúa a lo elegido en
// vez de reemplazarlo, así no se pierde una imagen o un texto ya escrito. Solo trabaja con texto
// para que lo usen igual el modo Markdown y el visual.

// Imagen con tamaño y posición como en Wiki.js (§4.4): ![texto](url =50%){.align-center}.
export const IMAGE = /(!\[[^\]\n]*\]\([^\s()]+)(?: +=([^)\s]*))?\)(?:\{\.align-(left|center|right)\})?/g;

export const imageText = (head: string, size: string, align: string) => `${head}${size ? ` =${size}` : ''})${align ? `{.align-${align}}` : ''}`;

const URL_ONLY = /^(?:https?:\/\/|\/)\S+$/;
const ITEM = /^(\s*)(?:[-*+] (?:\[[ xX]\] )?|\d+\. )/;

// El comienzo y el fin de las marcas de una línea, por regla.
const MARKS: Record<string, [string, string]> = {
  bold: ['**', '**'],
  italic: ['*', '*'],
  strike: ['~~', '~~'],
  code: ['`', '`'],
  kbd: ['[[', ']]'],
  math: ['$', '$'],
  secret: ['[[secret:', ']]'],
};

// Cambia cada línea con texto; las vacías separan párrafos y quedan igual.
function eachLine(text: string, fn: (line: string, i: number) => string): string {
  let i = 0;
  return text.split('\n').map((l) => (l.trim() ? fn(l, i++) : l)).join('\n');
}

// Las marcas van adentro de "- ", "## " o "> ": por fuera romperían la lista, el título o la cita.
const markLine = (line: string, [open, close]: [string, string]) =>
  line.replace(/^((?:\s*(?:[-*+] (?:\[[ xX]\] )?|\d+\. |#{1,6} |> ?))*\s*)(.*?)(\s*)$/, (_, lead, body, tail) => lead + open + body + close + tail);

// Un cerco más largo que cualquiera de adentro.
function fenced(text: string, info = ''): string {
  const longest = Math.max(2, ...[...text.matchAll(/`{3,}/g)].map((m) => m[0].length));
  const f = '`'.repeat(longest + 1);
  return `${f}${info}\n${text}\n${f}`;
}

// Una fila por línea; las celdas separadas por tabulación, que es como se pega desde una planilla.
function table(text: string): string {
  const rows = text.split('\n').filter((l) => l.trim()).map((l) => l.split('\t').map((c) => c.trim().replace(/\\?\|/g, '\\|')));
  const width = Math.max(...rows.map((r) => r.length));
  const line = (r: string[]) => `| ${Array.from({ length: width }, (_, i) => r[i] ?? '').join(' | ')} |`;
  return [line(rows[0] ?? []), line(Array(width).fill('---')), ...rows.slice(1).map(line)].join('\n');
}

// Las imágenes elegidas toman el tamaño y la posición del ejemplo; lo que el ejemplo no dice se
// conserva. Sin imagen, lo elegido pasa a ser su dirección o su descripción.
function image(row: string, sample: string, sel: string): string {
  const [first, second] = [...sample.matchAll(IMAGE)];
  if (!first) return sel;
  const [, , size = '', align = ''] = first;
  if (sel.match(IMAGE)) {
    const placed = sel.replace(IMAGE, (_, head, s = '', a = '') => imageText(head, size || s, row === 'image_row' ? '' : align || a));
    if (row !== 'image_row') return placed;
    const joined = placed.replace(/\)\s+(?=!\[)/g, ') ');
    return second && (sel.match(IMAGE) ?? []).length === 1 ? `${joined} ${second[0]}` : joined;
  }
  return sample.replace(/!\[([^\]]*)\]\(([^\s()]+)/, (_, alt, url) => (URL_ONLY.test(sel) ? `![${alt}](${sel}` : `![${sel.replace(/\s*\n\s*/g, ' ')}](${url}`));
}

// adapt aplica la regla row de la guía (sample es su ejemplo) a lo seleccionado, que llega sin
// espacios en los bordes. block: el resultado va en sus propias líneas.
export function adapt(row: string, sample: string, sel: string): { text: string; block: boolean } {
  const inline = (text: string) => ({ text, block: false });
  const block = (text: string) => ({ text, block: true });
  const multiline = sel.includes('\n');

  // Estas no caben en varias líneas: pasan a su versión de bloque.
  if (multiline && row === 'code') return block(fenced(sel));
  if (multiline && row === 'math') return block(`$$\n${sel}\n$$`);
  if (multiline && row === 'secret') return block(`:::secret\n${sel}\n:::`);
  const marks = MARKS[row];
  if (marks) return inline(eachLine(sel, (l) => markLine(l, marks)));
  if (row.startsWith('image')) return inline(image(row, sample, sel));

  const wiki = sel.match(/^\[\[([^\]|\n]+)(?:\|[^\]\n]*)?\]\]$/);
  switch (row) {
    case 'link':
      if (/^\[[^\]]*\]\([^)]*\)$/.test(sel)) return inline(sel);
      return inline(URL_ONLY.test(sel) ? sample.replace(/\([^)]*\)/, () => `(${sel})`) : sample.replace(/\[[^\]]*\]/, () => `[${sel}]`));
    case 'wikilink':
      return inline(wiki ? sel : `[[${sel}]]`);
    case 'wikilink_text':
      return inline(wiki ? sample.replace(/\[\[[^|]*/, () => `[[${wiki[1]}`) : sample.replace(/\|[^\]]*/, () => `|${sel}`));
    case 'h2':
    case 'h3':
      return block(eachLine(sel, (l) => `${row === 'h2' ? '##' : '###'} ${l.replace(/^\s*#{1,6} /, '')}`));
    case 'ul':
      return block(eachLine(sel, (l) => (ITEM.test(l) ? l.replace(ITEM, '$1- ') : `- ${l}`)));
    case 'ol':
      return block(numbered(sel));
    case 'task':
      return block(eachLine(sel, (l) => (ITEM.test(l) ? l.replace(ITEM, '$1- [ ] ') : `- [ ] ${l}`)));
    case 'quote':
      return block(quoted(sel));
    case 'callout':
      return block(`${sample.split('\n')[0]}\n${quoted(sel)}`);
    case 'table':
      return block(/^\|.*\|$/m.test(sel) ? sel : table(sel));
    case 'codeblock':
      return block(fenced(sel));
    case 'mermaid':
      return block(fenced(sel, 'mermaid'));
    case 'tabs':
      return block(sample.replace(/(::: tab [^\n]*\n)[\s\S]*?(\n:::)/, (_, open, close) => open + sel + close));
    case 'steps':
      return block(`:::steps\n${numbered(sel)}\n:::`);
    case 'details':
    case 'secret_block':
      return block(`${sample.split('\n')[0]}\n${sel}\n:::`);
    case 'footnote':
      return block(sel + sample.slice(sample.indexOf('[^1]')));
    default:
      // La línea divisoria, el índice y las subpáginas no llevan texto adentro: van después.
      return block(`${sel}\n\n${sample}`);
  }
}

const quoted = (text: string) => text.split('\n').map((l) => `> ${l}`.trimEnd()).join('\n');
const numbered = (text: string) => eachLine(text, (l, i) => (ITEM.test(l) ? l.replace(ITEM, `$1${i + 1}. `) : `${i + 1}. ${l}`));
