<script lang="ts">
  import { onMount, tick, untrack, type Snippet } from 'svelte';
  import type { EditorView } from '@codemirror/view';
  import { codeOf, mediaMarkdown, type Area, type EditorMode, type MediaFile, type Upload } from '../lib/api';
  import { adapt } from '../lib/adapt';
  import { createEditor, insertSample, type PageOption } from '../lib/editor';
  import { enhance } from '../lib/enhance';
  import { syncScroll } from '../lib/scrollsync';
  import { t, errorText } from '../lib/i18n/index.svelte';
  import Dialog from './Dialog.svelte';
  import MarkdownGuide from './MarkdownGuide.svelte';
  import EditorToolbar from './EditorToolbar.svelte';
  import FileBrowser from './FileBrowser.svelte';
  import type VisualEditorType from './VisualEditor.svelte';

  // El cuerpo del editor (SPEC §4.2): barra de formato, Markdown con vista previa, modo visual,
  // guía y archivos. Lo usan las páginas (Editor.svelte) y los sellados (SealedEditor.svelte), que
  // deciden cómo se dibuja la vista previa y a dónde van los archivos. Va fuera del <form> de
  // quien lo usa: el navegador de archivos trae formularios propios.
  // area: ofrece los archivos del área; un sellado no la pasa, porque esos van sin cifrar (§6.1).
  // imageSrc: con qué dirección se ve una imagen que el servidor todavía no tiene.
  let {
    markdown = $bindable(),
    error = $bindable(),
    lang,
    refs,
    render,
    upload,
    onsave,
    area,
    imageSrc,
    editorMode,
    oneditormode,
    options,
    children,
  }: {
    markdown: string;
    error: string;
    lang?: string;
    refs: PageOption[];
    render: (markdown: string) => Promise<string>;
    upload: (file: File) => Promise<Upload>;
    onsave: () => void;
    area?: Area;
    imageSrc?: (url: string) => string;
    editorMode: EditorMode;
    oneditormode?: (m: EditorMode) => void;
    options?: Snippet;
    children?: Snippet;
  } = $props();

  // Modo visual (§4.2): Milkdown se alterna con el Markdown, no es otra columna. CodeMirror sigue
  // montado y es la fuente del contenido: lo que escribe el modo visual se le pasa, y si el
  // contenido cambia por otro lado (plantilla, borrador, conflicto) el modo visual se rearma.
  let mode = $state<EditorMode>(untrack(() => editorMode));
  let visualKey = $state(0);
  let visual = $state<VisualEditorType>();
  let syncing = false; // el cambio de CodeMirror lo escribió el modo visual: no rearmarlo
  const loadVisual = () => import('./VisualEditor.svelte');

  let host: HTMLDivElement;
  let view: EditorView | undefined;
  let timer: ReturnType<typeof setTimeout>;
  let previewHtml = $state('');
  let preview = $state<HTMLElement>();
  let previewPane: HTMLElement;
  let guide = $state(false);

  // Lo último tecleado en el modo visual todavía no llegó a CodeMirror: pedirlo antes de guardar.
  export function flush() {
    if (mode === 'visual') visual?.flush();
  }

  export function replace(md: string) {
    view?.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: md } });
  }

  export function focus() {
    view?.focus();
  }

  export function openGuide() {
    guide = true;
  }

  function setMode(m: EditorMode) {
    if (m === mode) return;
    flush(); // antes de que el modo visual se desmonte
    mode = m;
    if (m === 'visual') visualKey++;
    else tick().then(focus);
    oneditormode?.(m);
  }

  function fromVisual(md: string) {
    if (!view || md === markdown) return;
    syncing = true;
    replace(md);
    syncing = false;
  }

  // writeHere escribe en el cursor del modo que está a la vista.
  function writeHere(text: string) {
    if (mode === 'visual' && visual) visual.insertMarkdown(text);
    else view?.dispatch(view.state.replaceSelection(text));
  }

  // Inserta un archivo; con select, deja elegido el texto alternativo de la imagen para escribir
  // la descripción encima (revisión KC-02). En el modo visual solo se inserta.
  function writeMedia(f: Upload, after: string, select: boolean) {
    const text = mediaMarkdown(f) + after;
    const from = view?.state.selection.main.from ?? 0;
    writeHere(text);
    if (select && view && mode !== 'visual' && text.startsWith('![')) {
      view.dispatch({ selection: { anchor: from + 2, head: from + text.indexOf('](') } });
    }
  }

  // Divisor entre el Markdown y la vista previa: se arrastra o se mueve con las flechas, y el
  // ancho queda en este navegador (es una preferencia de pantalla, no del perfil).
  const SPLIT_KEY = 'kw.editor.split';
  const clamp = (n: number) => Math.min(80, Math.max(20, Math.round(n)));
  // Sin almacenamiento (modo privado estricto, sitio bloqueado) localStorage lanza: el editor abre
  // igual, con el divisor al medio, y solo se pierde el recuerdo del ancho (QA-10).
  function savedSplit(): number {
    try {
      return clamp(Number(localStorage.getItem(SPLIT_KEY)) || 50);
    } catch {
      return 50;
    }
  }
  let split = $state(savedSplit());
  let body = $state<HTMLElement>();
  let dragging = false;

  // Por CSSOM y no con un atributo style: la CSP no deja estilos en línea (SPEC §14.5).
  $effect(() => {
    body?.style.setProperty('--kw-split', `${split}%`);
  });

  function setSplit(n: number) {
    split = clamp(n);
    try {
      localStorage.setItem(SPLIT_KEY, String(split));
    } catch {
      // ídem: el ancho vale solo hasta cerrar el editor
    }
  }

  function onSplitDown(e: PointerEvent) {
    dragging = true;
    (e.currentTarget as HTMLElement).setPointerCapture(e.pointerId);
  }

  function onSplitMove(e: PointerEvent) {
    if (!dragging || !body) return;
    const r = body.getBoundingClientRect();
    setSplit(((e.clientX - r.left) / r.width) * 100);
  }

  function onSplitKey(e: KeyboardEvent) {
    const step = { ArrowLeft: -5, ArrowRight: 5 }[e.key];
    if (step) {
      e.preventDefault();
      setSplit(split + step);
    } else if (e.key === 'Home' || e.key === 'End') {
      e.preventDefault();
      setSplit(e.key === 'Home' ? 20 : 80);
    }
  }

  $effect(() => {
    if (previewHtml && preview) enhance(preview);
  });

  // Pegar o arrastrar archivos los sube y escribe el enlace; nunca se guardan data: en el
  // Markdown (SPEC §4.4).
  async function attach(files: File[]) {
    error = '';
    for (const file of files) {
      try {
        writeMedia(await upload(file), '\n', files.length === 1);
      } catch (e) {
        error = errorText(codeOf(e));
      }
    }
  }

  // Vista previa con el mismo render del servidor, 300 ms después de dejar de escribir (SPEC §4.2).
  function schedulePreview() {
    clearTimeout(timer);
    timer = setTimeout(async () => {
      try {
        previewHtml = await render(markdown);
      } catch (e) {
        error = errorText(codeOf(e));
      }
    }, 300);
  }

  // Desde la guía de Markdown, en el cursor o sobre lo seleccionado. El foco vuelve al texto
  // cuando el diálogo ya se cerró.
  async function insert(row: string, text: string, block: boolean) {
    guide = false;
    if (!view) return;
    if (mode === 'visual' && visual) {
      const picked = visual.selected();
      visual.insertMarkdown(picked ? adapt(row, text, picked).text : text);
    } else insertSample(view, row, text, block);
    await tick();
    view.focus();
  }

  // El botón de imagen de la barra: el mismo camino que pegar o arrastrar un archivo (§4.4).
  let picker = $state<HTMLInputElement>();
  function pickImages(e: Event) {
    const input = e.currentTarget as HTMLInputElement;
    attach([...(input.files ?? [])]);
    input.value = '';
  }

  // "Archivos del área": un archivo ya subido se usa otra vez sin volver a subirlo (§4.4).
  let browsing = $state(false);
  async function pickFile(f: MediaFile) {
    browsing = false;
    if (!view) return;
    writeMedia(f, '', true);
    await tick();
    view.focus();
  }

  onMount(() => {
    view = createEditor(host, markdown, t('editor.source'), {
      onChange: (v) => {
        markdown = v;
        schedulePreview();
        if (mode === 'visual' && !syncing) visualKey++;
      },
      onSave: () => onsave(),
      onFiles: attach,
      pages: () => refs,
    });
    // Las dos columnas se desplazan juntas, y un clic en la vista previa lleva a esa línea (§4.2).
    const unsync = syncScroll(view, previewPane);
    schedulePreview();
    return () => {
      clearTimeout(timer);
      unsync();
      view?.destroy();
    };
  });
</script>

<!-- Como en el diseño aprobado: el formato a la izquierda, idioma y nivel a la derecha. -->
<div class="editor-bar">
  {#if mode === 'markdown'}<EditorToolbar view={() => view} onimage={() => picker?.click()} onfiles={area && (() => (browsing = true))} />{:else}<span></span>{/if}
  <div class="editor-bar-end">
    <div class="mode-switch" role="group" aria-label={t('editor.mode')}>
      <button type="button" aria-pressed={mode === 'markdown'} onclick={() => setMode('markdown')}>{t('editor.mode_markdown')}</button>
      <button type="button" aria-pressed={mode === 'visual'} onclick={() => setMode('visual')}>{t('editor.mode_visual')}</button>
    </div>
    {@render options?.()}
  </div>
</div>
{@render children?.()}
{#if error}<p class="error banner" role="alert">{error}</p>{/if}

{#if mode === 'visual'}
  <section class="editor-visual" aria-label={t('editor.mode_visual')}>
    {#await loadVisual() then { default: VisualEditor }}
      {#key visualKey}
        <VisualEditor bind:this={visual} {markdown} {imageSrc} label={t('editor.mode_visual')} onchange={fromVisual} onfiles={attach} onimage={() => picker?.click()} />
      {/key}
    {/await}
  </section>
{/if}
<div class="editor-body" class:hidden-mode={mode === 'visual'} bind:this={body}>
  <section class="editor-source" aria-label={t('editor.source')}>
    <div class="cm-host" bind:this={host}></div>
  </section>
  <!-- Un separador con foco y valor es un control (patrón ARIA "window splitter"), aunque Svelte no lo sepa. -->
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions, a11y_no_noninteractive_tabindex -->
  <div
    class="editor-split"
    role="separator"
    aria-orientation="vertical"
    aria-label={t('editor.split')}
    aria-valuenow={split}
    aria-valuemin={20}
    aria-valuemax={80}
    tabindex="0"
    onpointerdown={onSplitDown}
    onpointermove={onSplitMove}
    onpointerup={() => (dragging = false)}
    onkeydown={onSplitKey}
    ondblclick={() => setSplit(50)}
  ></div>
  <!-- Vista previa: HTML saneado por el servidor, igual al del lector. -->
  <section class="editor-preview" aria-label={t('page.preview')} bind:this={previewPane}>
    <p class="side-title">{t('page.preview')}</p>
    <div class="prose" {lang} bind:this={preview}>{@html previewHtml}</div>
  </section>
</div>

<!-- Un sellado adjunta cualquier archivo con este botón; una página tiene además "Archivos del área". -->
<input class="sr-only" type="file" accept={area ? 'image/*' : undefined} multiple tabindex="-1" aria-hidden="true" bind:this={picker} onchange={pickImages} />
{#if area}
  <Dialog title={t('files.title')} bind:open={browsing} wide>
    <FileBrowser {area} onpick={pickFile} />
  </Dialog>
{/if}
<Dialog title={t('mdguide.title')} bind:open={guide} wide>
  <MarkdownGuide oninsert={insert} />
</Dialog>
