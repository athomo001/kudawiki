<script lang="ts">
  import { untrack } from 'svelte';
  import { api, codeOf, type Area, type PageRef, type Upload } from '../lib/api';
  import { t, errorText } from '../lib/i18n/index.svelte';
  import { navigate } from '../lib/router.svelte';
  import { sealHeld, type HeldFile } from '../lib/seal';
  import Dialog from './Dialog.svelte';
  import FolderPicker, { slugify } from './FolderPicker.svelte';
  import Icon from './Icon.svelte';

  // El último paso de sellar (§6.1): dónde se guarda y cómo se abre. El texto ya está escrito en
  // el editor que lo abre. refs: los sellados propios, para elegir la carpeta. before: lo que
  // tiene que salir bien antes de sellar (borrar el borrador sin cifrar); onfail: no se selló.
  let {
    area,
    refs,
    path = '',
    title,
    markdown,
    files = [],
    open = $bindable(),
    before,
    onfail,
    oncreated,
  }: {
    area: Area;
    refs: PageRef[];
    path?: string;
    title: string;
    markdown: string;
    files?: HeldFile[];
    open: boolean;
    before?: () => Promise<void>;
    onfail?: () => void;
    oncreated: () => void;
  } = $props();

  let slug = $state('');
  let mode = $state<'password' | 'session'>('password');
  let password = $state('');
  let repeat = $state('');
  let accepted = $state(false);
  let picking = $state(false);
  let busy = $state(false);
  let error = $state('');
  const areaMedia = $derived(/\/api\/w\/[^/\s]+\/media\//.test(markdown));

  $effect(() => {
    if (!open) return;
    untrack(() => {
      slug = path || slug || slugify(title);
      password = repeat = error = '';
      accepted = false;
    });
  });

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    if (busy) return;
    error = '';
    const session = mode === 'session';
    if (!session && password !== repeat) {
      error = t('sealed.password_mismatch');
      return;
    }
    busy = true;
    const base = `/w/${area.slug}/sealed`;
    let id = '';
    let sending = ''; // el archivo que se está subiendo, para nombrarlo si falla
    try {
      await before?.();
      ({ id } = await api<{ id: string }>('POST', base, { slug: slug.trim(), title, markdown, ...(session ? { session } : { password }) }));
      const final = await sealHeld(markdown, files, async (file) => {
        sending = file.name;
        const body = new FormData();
        body.append('file', file);
        return api<Upload>('POST', `/sealed/${id}/files`, body);
      });
      sending = '';
      if (final !== markdown) await api('PUT', `/sealed/${id}`, { title, markdown: final, base_revision: 1 });
      open = false;
      oncreated();
      navigate(`${base}/${id}`);
    } catch (err) {
      const text = errorText(codeOf(err));
      error = sending ? `${sending}: ${text}` : text;
      // Sin todos sus archivos no queda a medias: se borra, y el texto sigue en el editor.
      if (id) await api('DELETE', `/sealed/${id}`, { confirm: 'BORRAR' }).catch(() => {}); // ignorado: queda en Sellados, donde su autor lo ve y lo borra
      onfail?.();
    } finally {
      busy = false;
    }
  }
</script>

<Dialog title={t('sealed.new')} bind:open>
  <form class="stack sealed-form" onsubmit={submit} autocomplete="off">
    <p class="muted small">{t('sealed.new_intro')}</p>
    <label class="field">{t('sealed.slug')}
      <span class="sealed-path"><span>{area.slug} / {t('sealed.section')} /</span> <input required maxlength="200" placeholder="legal/contrato" pattern="[a-z0-9]+(-[a-z0-9]+)*(/[a-z0-9]+(-[a-z0-9]+)*)*" title={t('page.slug_hint')} bind:value={slug} /></span>
    </label>
    <p><button type="button" class="link" onclick={() => (picking = true)}><Icon name="folder" size={14} /> {t('picker.open')}</button></p>
    {#if areaMedia}<p class="notice review-notice strong" role="status">{t('sealed.area_media')}</p>{/if}
    <fieldset class="sealed-mode">
      <legend>{t('sealed.open_with')}</legend>
      {#each ['password', 'session'] as const as m (m)}
        <label>
          <input type="radio" name="sealed-mode" value={m} bind:group={mode} aria-describedby={`sealed-mode-${m}`} />
          <span>{t(`sealed.by_${m}`)} <small id={`sealed-mode-${m}`} class="muted">{t(`sealed.by_${m}_hint`)}</small></span>
        </label>
      {/each}
    </fieldset>
    {#if mode === 'password'}
      <div class="sealed-passwords">
        <label class="field">{t('sealed.password')} <input type="password" required minlength="12" autocomplete="new-password" aria-describedby="sealed-password-hint" bind:value={password} /></label>
        <label class="field">{t('sealed.password_repeat')} <input type="password" required minlength="12" autocomplete="new-password" bind:value={repeat} /></label>
      </div>
      <p id="sealed-password-hint" class="muted small">{t('sealed.password_hint')}</p>
      <div class="sealed-lost" role="note">
        <strong>{t('sealed.lost_title')}</strong>
        <p>{t('sealed.lost_body')}</p>
        <label><input type="checkbox" required bind:checked={accepted} /> {t('sealed.lost_accept')}</label>
      </div>
    {/if}
    {#if error}<p class="error" role="alert">{error}</p>{/if}
    <div class="form-actions">
      <button type="submit" class="primary" disabled={busy}>{busy ? t('sealed.sealing') : t('sealed.create')}</button>
      <button type="button" class="link" disabled={busy} onclick={() => (open = false)}>{t('common.cancel')}</button>
    </div>
  </form>
</Dialog>

<Dialog title={t('picker.title')} bind:open={picking}>
  <FolderPicker {refs} rootLabel={t('sealed.section')} bind:path={slug} {title} />
  <p class="picker-result">{t('picker.result')} <code>{area.slug} / {t('sealed.section')} / {slug}</code></p>
  <button type="button" class="primary" onclick={() => (picking = false)}>{t('picker.done')}</button>
</Dialog>
