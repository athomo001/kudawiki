<script lang="ts">
  import { api, codeOf, type Area, type PageRef } from '../lib/api';
  import { t, errorText } from '../lib/i18n/index.svelte';
  import { navigate } from '../lib/router.svelte';
  import { takeForSeal } from '../lib/seal';
  import Dialog from '../components/Dialog.svelte';
  import FolderPicker from '../components/FolderPicker.svelte';
  import Icon from '../components/Icon.svelte';

  // Sellar un documento (§6.1). Sin autoguardado ni borradores: lo escrito vive solo en este
  // formulario hasta que se sella, nunca en localStorage (§6). Los archivos se adjuntan después:
  // van cifrados con la llave del documento, que nace al sellarlo. refs: los sellados propios,
  // para elegir la carpeta.
  let { area, refs, oncreated }: { area: Area; refs: PageRef[]; oncreated: () => void } = $props();

  // Desde "Sellar documento" del editor llega lo que ya se había escrito.
  const start = takeForSeal();
  let slug = $state(start.slug);
  let title = $state(start.title);
  let markdown = $state(start.markdown);
  let password = $state('');
  let repeat = $state('');
  let mode = $state<'password' | 'session'>('password');
  let accepted = $state(false);
  let picking = $state(false);
  const areaMedia = $derived(/\/api\/w\/[^/\s]+\/media\//.test(markdown));
  let busy = $state(false);
  let error = $state('');
  const base = $derived(`/w/${area.slug}`);

  async function submit(e: SubmitEvent) {
    e.preventDefault();
    error = '';
    const session = mode === 'session';
    if (!session && password !== repeat) {
      error = t('sealed.password_mismatch');
      return;
    }
    busy = true;
    try {
      const { id } = await api<{ id: string }>('POST', `${base}/sealed`, { slug: slug.trim(), title, markdown, ...(session ? { session } : { password }) });
      password = repeat = markdown = '';
      oncreated();
      navigate(`${base}/sealed/${id}`);
    } catch (err) {
      error = errorText(codeOf(err));
    } finally {
      busy = false;
    }
  }
</script>

<h1>{t('sealed.new')}</h1>
<p class="muted">{t('sealed.new_intro')}</p>
<form class="stack sealed-form" onsubmit={submit} autocomplete="off">
  <label class="field">{t('sealed.slug')}
    <span class="sealed-path"><span>{area.slug} / {t('sealed.section')} /</span> <input required maxlength="200" placeholder="legal/contrato" aria-describedby="sealed-path-hint" bind:value={slug} /></span>
  </label>
  <p id="sealed-path-hint" class="muted small">{t('sealed.path_hint')}</p>
  <p><button type="button" class="link" onclick={() => (picking = true)}><Icon name="folder" size={14} /> {t('picker.open')}</button></p>
  <label class="field">{t('page.title')} <input required maxlength="200" bind:value={title} /></label>
  <label class="field">{t('sealed.content')} <textarea rows="14" bind:value={markdown}></textarea></label>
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
      <label class="field">{t('sealed.password')} <input type="password" required minlength="12" autocomplete="new-password" bind:value={password} /></label>
      <label class="field">{t('sealed.password_repeat')} <input type="password" required minlength="12" autocomplete="new-password" bind:value={repeat} /></label>
    </div>
    <p class="muted small">{t('sealed.password_hint')}</p>
    <div class="sealed-lost" role="note">
      <strong>{t('sealed.lost_title')}</strong>
      <p>{t('sealed.lost_body')}</p>
      <label><input type="checkbox" required bind:checked={accepted} /> {t('sealed.lost_accept')}</label>
    </div>
  {/if}
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <div class="form-actions">
    <button type="submit" class="primary" disabled={busy}>{t('sealed.create')}</button>
    <a href={base}>{t('common.cancel')}</a>
  </div>
</form>

<Dialog title={t('picker.title')} bind:open={picking}>
  <FolderPicker {refs} rootLabel={t('sealed.section')} bind:path={slug} {title} />
  <p class="picker-result">{t('picker.result')} <code>{area.slug} / {t('sealed.section')} / {slug}</code></p>
  <button type="button" class="primary" onclick={() => (picking = false)}>{t('picker.done')}</button>
</Dialog>
