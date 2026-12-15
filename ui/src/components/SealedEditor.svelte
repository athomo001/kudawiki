<script lang="ts">
  import type { EditorMode, Upload } from '../lib/api';
  import type { PageOption } from '../lib/editor';
  import { t } from '../lib/i18n/index.svelte';
  import Icon from './Icon.svelte';
  import MarkdownEditor from './MarkdownEditor.svelte';

  // Un sellado, nuevo o ya sellado, en el mismo editor que las páginas (§4.2, §6.1). Sin
  // autoguardado ni borradores: lo escrito no se guarda hasta que se sella o se guarda a mano.
  let {
    title = $bindable(),
    markdown = $bindable(),
    error = $bindable(),
    back,
    place,
    action,
    busy = false,
    refs = [],
    render,
    upload,
    imageSrc,
    onsubmit,
    editorMode,
    oneditormode,
  }: {
    title: string;
    markdown: string;
    error: string;
    back: string;
    place: string; // dónde está o va a estar
    action: string; // el texto del botón que sella o guarda
    busy?: boolean;
    refs?: PageOption[];
    render: (markdown: string) => Promise<string>;
    upload: (file: File) => Promise<Upload>;
    imageSrc?: (url: string) => string;
    onsubmit: () => void;
    editorMode: EditorMode;
    oneditormode?: (m: EditorMode) => void;
  } = $props();

  let form: HTMLFormElement;
  let editor = $state<ReturnType<typeof MarkdownEditor>>();

  function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    editor?.flush();
    onsubmit();
  }
</script>

<div class="editor">
  <header>
    <form class="editor-head" bind:this={form} onsubmit={submit}>
      <a class="editor-back" href={back} aria-label={t('editor.back')} title={t('editor.back')}><Icon name="back" /></a>
      <div class="editor-title">
        <input class="title-input" required maxlength="200" aria-label={t('page.title')} placeholder={t('page.title')} bind:value={title} />
        <div class="editor-path"><Icon name="lock" size={14} /> {place}</div>
      </div>
      <button type="button" class="editor-btn" onclick={() => editor?.openGuide()}><Icon name="help" size={16} /> {t('mdguide.open')}</button>
      <a class="editor-btn" href={back}>{t('editor.discard')}</a>
      <button type="submit" class="editor-btn editor-save" disabled={busy}>{action}</button>
    </form>
  </header>
  <MarkdownEditor bind:this={editor} bind:markdown bind:error {refs} {render} {upload} {imageSrc} onsave={() => form.requestSubmit()} {editorMode} {oneditormode}>
    <p class="editor-note">{t('sealed.no_drafts')} {t('sealed.attach_hint')}</p>
  </MarkdownEditor>
</div>
