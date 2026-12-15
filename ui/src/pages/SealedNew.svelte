<script lang="ts">
  import { api, type Area, type EditorMode, type PageRef } from '../lib/api';
  import { t } from '../lib/i18n/index.svelte';
  import { holdFile, showHeld, type HeldFile } from '../lib/seal';
  import SealDialog from '../components/SealDialog.svelte';
  import SealedEditor from '../components/SealedEditor.svelte';

  // Sellar un documento (§6.1): se escribe en el editor de siempre y, al sellar, un diálogo pide
  // la ruta y cómo se abre. refs: las páginas, para los [[enlaces]]; sealedRefs: los sellados propios.
  let {
    area,
    refs,
    sealedRefs,
    oncreated,
    editorMode,
    oneditormode,
  }: {
    area: Area;
    refs: PageRef[];
    sealedRefs: PageRef[];
    oncreated: () => void;
    editorMode: EditorMode;
    oneditormode: (m: EditorMode) => void;
  } = $props();

  let title = $state('');
  let markdown = $state('');
  let error = $state('');
  let sealing = $state(false);
  let files = $state.raw<HeldFile[]>([]);

  async function upload(file: File) {
    const f = await holdFile(file);
    files = [...files, f];
    return { id: '', name: file.name, mime: file.type, url: f.url };
  }

  const render = async (md: string) => showHeld((await api<{ html: string }>('POST', `/w/${area.slug}/render`, { markdown: md })).html, files);
  const imageSrc = (url: string) => files.find((f) => f.url === url)?.src || url;
</script>

<SealedEditor
  bind:title
  bind:markdown
  bind:error
  back={`/w/${area.slug}`}
  place={`${area.slug} / ${t('sealed.section')}`}
  action={t('sealed.create')}
  {refs}
  {render}
  {upload}
  {imageSrc}
  onsubmit={() => (sealing = true)}
  {editorMode}
  {oneditormode}
/>
<SealDialog {area} refs={sealedRefs} {title} {markdown} {files} bind:open={sealing} {oncreated} />
