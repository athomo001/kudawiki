<script lang="ts">
  import { onMount, tick } from 'svelte';
  import {
    api,
    ApiError,
    canEdit,
    codeOf,
    rankOf,
    timeAgo,
    type Area,
    type Conflict,
    type Draft,
    type DraftRef,
    type Template,
    type Level,
    type EditorMode,
    type Page,
    type PageRef,
    type PresenceEditor,
    type ProposalDetail,
    type Upload,
  } from '../lib/api';
  import { t, errorText, locale } from '../lib/i18n/index.svelte';
  import { navigate, route } from '../lib/router.svelte';
  import Icon from '../components/Icon.svelte';
  import DiffView from '../components/DiffView.svelte';
  import Dialog from '../components/Dialog.svelte';
  import LevelBadge from '../components/LevelBadge.svelte';
  import FolderPicker, { slugify } from '../components/FolderPicker.svelte';
  import MarkdownEditor from '../components/MarkdownEditor.svelte';
  import SealDialog from '../components/SealDialog.svelte';

  // Editor a pantalla completa, con el diseño aprobado (SPEC §15). Sin slug es una página nueva.
  // Guardar envía base_revision: si otra persona guardó antes, el servidor responde 409 con su
  // revisión y el diff, y se resuelve aquí sin perder lo escrito (SPEC §4.1).
  // refs: el árbol del área, para elegir la carpeta sin adivinar la ruta.
  // Con proposal se edita una propuesta (§5.2): su autor la corrige, o un admin la modifica
  // antes de aprobarla. Donde la ruta pide revisión, guardar envía una propuesta (§5.1).
  let {
    area,
    slug,
    proposal,
    selfId,
    refs,
    sealedRefs,
    onsealed,
    onsaved,
    editorMode = 'markdown',
    oneditormode,
  }: {
    area: Area;
    slug?: string;
    proposal?: string;
    selfId: string;
    refs: PageRef[];
    sealedRefs: PageRef[]; // los sellados propios, para elegir su carpeta al sellar (§6.1)
    onsealed: () => void;
    onsaved: () => void;
    editorMode?: EditorMode;
    oneditormode?: (m: EditorMode) => void;
  } = $props();

  const formId = $props.id();
  // El cuerpo del editor se monta cuando ya está el contenido con que empieza.
  let ready = $state(false);
  let editor = $state<ReturnType<typeof MarkdownEditor>>();

  let title = $state('');
  // Ruta de la página: en una nueva es dónde se crea; en una existente, cambiarla la mueve al
  // guardar, con sus subpáginas, igual que "Mover" en el lector (SPEC §4.1).
  let path = $state('');
  let markdown = $state('');
  let summary = $state('');
  let tags = $state('');
  // Descripción corta e ícono (§4.1): metadatos, como las etiquetas; no crean revisión.
  let description = $state('');
  let icon = $state('');
  let lang = $state<'es' | 'en'>('es');
  // null = heredar del padre (página nueva) o no cambiar; solo se ofrecen niveles hasta el propio.
  let level = $state<Level | null>(null);
  const levels = $derived(([1, 2, 3] as Level[]).filter((n) => n <= rankOf(area.role)));
  let base = $state(0);
  let busy = $state(false);
  let error = $state('');
  let conflict = $state<Conflict | null>(null);
  let picking = $state(false);
  // mustPropose: en esta ruta quien escribe no publica directo. draft: la propuesta que se edita.
  let mustPropose = $state(false);
  let draft = $state<ProposalDetail | null>(null);
  // Comentario para el autor cuando un admin aprueba con modificaciones.
  let comment = $state('');
  const approving = $derived(!!draft && draft.author_id !== selfId);
  const proposing = $derived(!draft && mustPropose);
  // Por propuesta solo viajan el título, el contenido y el idioma: la ruta, el nivel y los
  // metadatos los cambia quien publica directo.
  const contentOnly = $derived(!!draft || mustPropose);
  const back = $derived(proposal ? `/w/${area.slug}/proposals/${proposal}` : slug ? `/w/${area.slug}/p/${slug}` : `/w/${area.slug}`);

  async function upload(file: File) {
    const body = new FormData();
    body.append('file', file);
    return api<Upload>('POST', `/w/${area.slug}/media`, body);
  }

  const render = async (md: string) => (await api<{ html: string }>('POST', `/w/${area.slug}/render`, { markdown: md })).html;

  const target = $derived(slug ?? path.trim());
  // Página nueva: la ruta sigue al título (carpeta + título en minúsculas) hasta que se edita a mano.
  let pathTouched = $state(false);
  function followTitle() {
    if (slug || draft || pathTouched) return;
    const folder = path.includes('/') ? path.slice(0, path.lastIndexOf('/') + 1) : '';
    path = folder + slugify(title);
  }
  // Mismas reglas que la ruta válida, aplicadas solas al salir del campo.
  const normalizePath = () => (path = path.split('/').map(slugify).filter(Boolean).join('/'));
  // Etiquetas: las mismas reglas del servidor (§4.6), para marcar cada una antes de guardar.
  const tagList = $derived(tags.split(',').map((s) => s.trim()).filter(Boolean));
  const tagOk = (s: string) => /^[\p{L}\p{N}][\p{L}\p{N} _-]*$/u.test(s) && [...s].length <= 30;

  const slugPattern =/^[a-z0-9]+(-[a-z0-9]+)*(\/[a-z0-9]+(-[a-z0-9]+)*)*$/;

  // Devuelve la propuesta abierta de quien escribe en esa ruta ('' si no tiene): lo que envíe se
  // suma ahí (§5.2).
  const checkApproval = async (to: string) => {
    const a = await api<{ must_propose: boolean; open_proposal: string }>('GET', `/w/${area.slug}/approval/${to}`);
    mustPropose = a.must_propose;
    return a.open_proposal;
  };
  // Se llegó desde la página porque ya había una propuesta abierta en ella.
  const continued = new URLSearchParams(route.query).has('continued');
  // Desde la página, con la propuesta rechazada: guardar también la reenvía, como enviar desde la
  // página (§5.2).
  const resend = $derived(continued && draft?.status === 'rejected' && !approving);

  // Autoguardado en el servidor (SPEC §4.11): cada 10 s, si el título, el contenido o la ruta
  // cambiaron desde lo último guardado. Solo al editar una página, nueva o existente: una
  // propuesta abierta ya vive en el servidor. Una página nueva se guarda cuando tiene ruta, que
  // es su clave; el servidor borra el borrador al publicar o proponer.
  const AUTOSAVE_MS = 10_000;
  const autosaves = $derived(!proposal);
  let lastKey = ''; // ruta, título y contenido como están en el servidor (la página o el borrador)
  let draftSlug = ''; // ruta del borrador que guardó esta edición; '' si todavía ninguno
  let saving: Promise<void> | undefined;
  let closed = false; // ya se publicó o se descartó: no se autoguarda más
  let autosaveTimer: ReturnType<typeof setInterval>;
  let savedAt = $state('');
  let draftFailed = $state(false);
  // recover: el borrador de esta página que quedó de antes; pending: las páginas nuevas sin
  // publicar. Mientras no se decide qué hacer con un borrador viejo, el autoguardado no lo pisa.
  let recover = $state<Draft | null>(null);
  let pending = $state<DraftRef[]>([]);
  // Si no se pudo saber si hay un borrador guardado, el autoguardado no arranca: lo pisaría sin
  // ofrecer recuperarlo (revisión KQ-08). Un 404 es lo normal: no hay nada sin publicar.
  let draftsUnknown = $state(false);
  let opened: Page | undefined; // la página tal como se abrió, para comparar con su borrador

  function checkDrafts() {
    draftsUnknown = false;
    const p = opened;
    const req = p
      ? api<Draft>('GET', `/w/${area.slug}/drafts/${p.slug}`).then((d) => {
          if (d.title !== p.title || d.markdown !== p.markdown) recover = d;
        })
      : api<DraftRef[]>('GET', `/w/${area.slug}/drafts`).then((list) => {
          pending = list;
        });
    req.catch((e) => (draftsUnknown = !(e instanceof ApiError && e.status === 404)));
  }
  let published = $state(0); // revisión publicada al abrir: avisa si el borrador quedó atrás
  const needsPath = $derived(autosaves && !slug && !slugPattern.test(path.trim()) && !!(title.trim() || markdown.trim()));

  const draftKey = () => `${target}\u0000${title}\u0000${markdown}`;

  function autosave() {
    const to = target;
    if (!autosaves || closed || busy || saving || recover || draftsUnknown || !ready || !slugPattern.test(to)) return;
    if (draftKey() === lastKey || pending.some((d) => d.slug === to) || !(title.trim() || markdown.trim())) return;
    const key = draftKey();
    const prev = draftSlug;
    saving = api('PUT', `/w/${area.slug}/drafts/${to}`, { title, markdown, base_revision: base })
      .then(async () => {
        draftSlug = to;
        lastKey = key;
        savedAt = new Date().toISOString();
        draftFailed = false;
        // En una página nueva la ruta es la clave: si cambió, el borrador de la ruta vieja sobra.
        if (prev && prev !== to) await api('DELETE', `/w/${area.slug}/drafts/${prev}`).catch(() => {}); // ignorado: sobra: si queda, es un borrador más en la lista
      })
      .catch(() => {
        draftFailed = true;
      })
      .finally(() => (saving = undefined));
  }

  // Recuperar un borrador: si quedó sobre una revisión vieja, guardar muestra el conflicto con
  // las diferencias, como cuando otra persona guarda antes (§4.1).
  function useDraft(d: Draft) {
    recover = null;
    pending = pending.filter((x) => x.slug !== d.slug);
    title = d.title;
    base = d.base_revision;
    if (!slug) path = d.slug;
    editor?.replace(d.markdown);
    draftSlug = target;
    lastKey = draftKey();
    editor?.focus();
  }

  async function recoverNew(ref: DraftRef) {
    try {
      useDraft(await api<Draft>('GET', `/w/${area.slug}/drafts/${ref.slug}`));
    } catch (e) {
      error = errorText(codeOf(e));
    }
  }

  async function dropDraft(to: string) {
    try {
      await api('DELETE', `/w/${area.slug}/drafts/${to}`);
      recover = null;
      pending = pending.filter((x) => x.slug !== to);
    } catch (e) {
      error = errorText(codeOf(e));
    }
  }

  // Descartar borra lo que autoguardó esta edición; un borrador viejo que no se recuperó queda.
  async function discard() {
    closed = true;
    await saving;
    if (draftSlug) await api('DELETE', `/w/${area.slug}/drafts/${draftSlug}`).catch(() => {}); // ignorado: ya descartado: si queda, es un borrador más en la lista
    navigate(back);
  }

  // Sellar lo que se está escribiendo (§6.1): el diálogo pide la ruta y cómo se abre.
  let sealing = $state(false);
  let titleInput: HTMLInputElement;
  function seal() {
    editor?.flush();
    if (titleInput.reportValidity()) sealing = true;
  }

  // El borrador autoguardado va sin cifrar: si no se puede borrar, no se sella.
  async function dropBeforeSeal() {
    closed = true;
    await saving;
    if (draftSlug) await api('DELETE', `/w/${area.slug}/drafts/${draftSlug}`);
    draftSlug = lastKey = '';
  }

  const timeOf = (iso: string) => new Intl.DateTimeFormat(locale(), { timeStyle: 'short' }).format(new Date(iso));

  // Aviso de edición concurrente (§4.11): quién más tiene la página abierta en el editor. El
  // navegador reconecta solo si la conexión se corta, y deja de intentar ante un 404.
  let others = $state<string[]>([]);
  let presence: EventSource | undefined;
  const othersText = $derived(
    others.length
      ? t(others.length === 1 ? 'editor.presence_one' : 'editor.presence_many', {
          names: new Intl.ListFormat(locale(), { type: 'conjunction' }).format(others),
        })
      : '',
  );

  function watchPresence(to: string) {
    presence = new EventSource(`/api/w/${area.slug}/presence/${to}`);
    presence.onmessage = (e) => {
      const { editors } = JSON.parse(e.data) as { editors: PresenceEditor[] };
      others = editors.filter((x) => x.id !== selfId).map((x) => x.name);
    };
    presence.onerror = () => (others = []);
  }

  // En una página nueva el modo depende de la carpeta (§5.2.1): se vuelve a preguntar al cambiar la ruta.
  let approvalTimer: ReturnType<typeof setTimeout>;
  $effect(() => {
    const to = path.trim();
    if (slug || proposal || !slugPattern.test(to)) return;
    clearTimeout(approvalTimer);
    approvalTimer = setTimeout(() => checkApproval(to).catch(() => {}), 300); // ignorado: solo cambia el texto del botón: el servidor decide al guardar
  });

  async function save(e?: SubmitEvent) {
    e?.preventDefault();
    if (busy) return;
    editor?.flush();
    busy = true;
    error = '';
    // Un autoguardado en camino llegaría después y dejaría un borrador de lo ya publicado.
    closed = true;
    await saving;
    try {
      if (draft || proposing) return await sendProposal();
      await api('PUT', `/w/${area.slug}/pages/${target}`, {
        title, markdown, lang, base_revision: base, change_summary: summary, review_interval_days: base ? 0 : reviewDays,
      });
      // Las etiquetas son metadatos, no contenido: no crean revisión (SPEC §4.6).
      const list = tags.split(',').map((s) => s.trim()).filter(Boolean);
      const meta = { tags: list, description, icon: icon.trim() };
      await api('PATCH', `/w/${area.slug}/meta/${target}`, level ? { ...meta, level } : meta);
      const to = path.trim();
      const moving = !!slug && to !== slug;
      if (moving) {
        try {
          await api('POST', `/w/${area.slug}/move/${slug}`, { to });
        } catch (err) {
          // El contenido ya quedó guardado en la ruta vieja: se sigue editando desde esa revisión.
          base = (await api<Page>('GET', `/w/${area.slug}/pages/${slug}`)).revision;
          throw err;
        }
      }
      onsaved();
      navigate(`/w/${area.slug}/p/${moving ? to : target}`);
    } catch (err) {
      closed = false;
      if (err instanceof ApiError && err.code === 'conflict' && err.detail.current) conflict = err.detail.current as Conflict;
      else error = errorText(codeOf(err));
      // El área pasó a pedir revisión mientras se escribía: el botón cambia a "Enviar a revisión".
      if (codeOf(err) === 'approval_required') mustPropose = true;
    } finally {
      busy = false;
    }
  }

  // Propuesta nueva, corrección del autor o aprobación con modificaciones (§5.2).
  async function sendProposal() {
    const body = { slug: target, title, markdown, lang, base_revision: base, change_summary: summary };
    if (!draft) {
      const { id } = await api<{ id: string }>('POST', `/w/${area.slug}/proposals`, body);
      onsaved();
      navigate(`/w/${area.slug}/proposals/${id}`);
    } else if (approving) {
      await api('POST', `/w/${area.slug}/proposals/${draft.id}/approve`, { comment, edit: body });
      onsaved();
      navigate(`/w/${area.slug}/p/${draft.slug}`);
    } else {
      await api('PATCH', `/w/${area.slug}/proposals/${draft.id}`, body);
      if (resend) await api('POST', `/w/${area.slug}/proposals/${draft.id}/submit`);
      navigate(`/w/${area.slug}/proposals/${draft.id}`);
    }
  }

  // Al abrir una propuesta: con conflicto se rehace sobre la versión actual, a la vista de lo que
  // la página cambió. Sin conflicto, el autor sigue sobre su base (se mezcla al aprobar) y el admin
  // parte de lo que se publicaría.
  function openDraft(p: ProposalDetail) {
    draft = p;
    const merged = approving && !p.conflict;
    title = merged ? p.result_title : p.title;
    lang = p.lang;
    path = p.slug;
    summary = p.summary;
    base = p.new_page ? 0 : p.conflict || approving ? p.current_revision : p.base_revision;
    return merged ? p.result : p.markdown;
  }

  // Plantillas (§4.9): una página nueva puede empezar desde una. El servidor llena {{fecha}} con
  // el día de quien la usa, {{autor}} y {{titulo}} (el título escrito, o el de la plantilla).
  let templates = $state<Template[]>([]);
  let choosing = $state(false);
  // El intervalo de revisión de la plantilla (§4.8): la página nace con él.
  let reviewDays = $state(0);
  async function useTemplate(tpl: Template) {
    const d = new Date();
    const today = `${d.getFullYear()}-${String(d.getMonth() + 1).padStart(2, '0')}-${String(d.getDate()).padStart(2, '0')}`;
    try {
      const u = await api<Template>('GET', `/w/${area.slug}/templates/${tpl.id}/use?title=${encodeURIComponent(title)}&today=${today}`);
      choosing = false;
      title = u.title;
      editor?.replace(u.markdown ?? '');
      if (levels.includes(u.level)) level = u.level;
      tags = u.tags.join(', ');
      reviewDays = u.review_interval_days;
      await tick();
      editor?.focus();
    } catch (e) {
      error = errorText(codeOf(e));
    }
  }

  // Guardar encima: se toma la revisión que ganó como base, a sabiendas de lo que se pisa.
  function keepMine() {
    if (!conflict) return;
    base = conflict.revision;
    conflict = null;
    save();
  }

  // Descartar lo propio: el editor pasa a la versión guardada y se sigue desde ahí.
  async function loadTheirs() {
    try {
      const p = await api<Page>('GET', `/w/${area.slug}/pages/${target}`);
      title = p.title;
      base = p.revision;
      editor?.replace(p.markdown);
      conflict = null;
    } catch (e) {
      error = errorText(codeOf(e));
    }
  }

  onMount(() => {
    if (proposal) {
      api<ProposalDetail>('GET', `/w/${area.slug}/proposals/${proposal}`)
        .then((p) => {
          markdown = openDraft(p);
          ready = true;
          if (!p.new_page) watchPresence(p.slug);
        })
        .catch((e) => (error = errorText(e instanceof ApiError && e.status === 404 ? 'not_found' : codeOf(e))));
    } else if (!slug) {
      // "Escribir portada" en el inicio del área llega con la ruta ya puesta (?path=portada, §4.17).
      path = new URLSearchParams(route.query).get('path') ?? '';
      ready = true;
      lastKey = draftKey();
      checkDrafts();
      api<Template[]>('GET', `/w/${area.slug}/templates`)
        .then((list) => (templates = list))
        .catch(() => {}); // ignorado: sin plantillas se escribe desde cero
    } else {
      api<Page>('GET', `/w/${area.slug}/pages/${slug}`)
        .then((p) => {
          ({ title, markdown } = p);
          tags = (p.tags ?? []).join(', ');
          description = p.description;
          icon = p.icon;
          lang = p.lang;
          level = p.level;
          base = published = p.revision;
          path = p.slug;
          ready = true;
          lastKey = draftKey();
          watchPresence(p.slug);
          opened = p;
          checkDrafts();
          return checkApproval(p.slug).then((open) => {
            // Con una propuesta abierta en esta página se sigue desde ella y no desde lo publicado:
            // partir de la página perdería la vuelta anterior al sumar el envío (§5.2).
            if (open && mustPropose) navigate(`/w/${area.slug}/proposals/${open}/edit?continued=1`, { replace: true });
          });
        })
        .catch((e) => (error = errorText(e instanceof ApiError && e.status === 404 ? 'not_found' : codeOf(e))));
    }
    autosaveTimer = setInterval(autosave, AUTOSAVE_MS);
    return () => {
      clearTimeout(approvalTimer);
      clearInterval(autosaveTimer);
      // Salir del editor por otro camino (volver, un enlace) guarda lo último escrito.
      autosave();
      presence?.close();
    };
  });
</script>

<div class="editor">
  <!-- El formulario es solo la cabecera: los campos de más abajo se le suman con form=. -->
  <header><form id={formId} class="editor-head" onsubmit={save}>
    <a class="editor-back" href={back} aria-label={t('editor.back')} title={t('editor.back')}><Icon name="back" /></a>
    <div class="editor-title">
      <input class="title-input" required maxlength="200" aria-label={t('page.title')} placeholder={t('page.title')} bind:this={titleInput} bind:value={title} oninput={followTitle} />
      <div class="editor-path">
        <label class="path-field">
          {area.slug} /
          <input
            class="slug-input"
            required
            pattern="[a-z0-9]+(-[a-z0-9]+)*(/[a-z0-9]+(-[a-z0-9]+)*)*"
            aria-label={t('page.slug')}
            readonly={contentOnly && !!(slug || draft)}
            title={slug ? t('page.move_hint') : t('page.slug_hint')}
            placeholder="redes/vpn/procedimiento"
            size={Math.max(path.length + 2, 24)}
            bind:value={path}
            oninput={() => (pathTouched = true)}
            onblur={normalizePath}
          />
        </label>
        {#if !(contentOnly && (slug || draft))}
          <button type="button" class="path-pick" onclick={() => (picking = true)}><Icon name="folder" size={14} /> {t('picker.open')}</button>
        {/if}
        {#if draft && base}<span>· {t('editor.proposal_rev', { n: String(base) })}</span>
        {:else if slug}<span>· {t('editor.editing_rev', { n: String(base) })}</span>{/if}
        {#if autosaves}
          <span class="draft-status" role="status">
            {#if draftFailed}· {t('editor.draft_failed')}
            {:else if savedAt}· {t('editor.draft_saved', { time: timeOf(savedAt) })}
            {:else if needsPath}· {t('editor.draft_needs_path')}{/if}
          </span>
        {/if}
      </div>
    </div>
    {#if templates.length}
      <button type="button" class="editor-btn" onclick={() => (choosing = true)}><Icon name="template" size={16} /> {t('templates.use')}</button>
    {/if}
    <button type="button" class="editor-btn" onclick={() => editor?.openGuide()}><Icon name="help" size={16} /> {t('mdguide.open')}</button>
    {#if !slug && !proposal && canEdit(area) && !area.audit}
      <button type="button" class="editor-btn" title={t('sealed.from_editor_hint')} onclick={seal}><Icon name="lock" size={16} /> {t('sealed.new')}</button>
    {/if}
    <button type="button" class="editor-btn" onclick={discard}>{t('editor.discard')}</button>
    <button type="submit" class="editor-btn editor-save" disabled={busy}>
      {#if busy}{proposing || resend ? t('editor.sending') : t('common.saving')}
      {:else if approving}{t('proposals.approve')}
      {:else if resend}{t('editor.submit_review')}
      {:else if draft}{t('editor.save_proposal')}
      {:else if proposing}{t('editor.submit_review')}
      {:else}{t('common.save')}{/if}
    </button>
  </form></header>

  {#if othersText}<p class="editor-note editor-presence" role="status"><Icon name="people" size={16} /> {othersText}</p>{/if}
  {#if draftsUnknown}
    <p class="editor-note" role="alert">
      {t('editor.drafts_unknown')}
      <button type="button" class="link" onclick={checkDrafts}>{t('common.retry')}</button>
    </p>
  {/if}
  {#if recover}
    {@const d = recover}
    <div class="editor-note draft-note">
      <p>
        {d.base_revision < published
          ? t('editor.draft_found_stale', { when: timeAgo(d.updated_at, locale()), base: String(d.base_revision), n: String(published) })
          : t('editor.draft_found', { when: timeAgo(d.updated_at, locale()) })}
      </p>
      <button type="button" class="secondary" onclick={() => useDraft(d)}>{t('editor.draft_recover')}</button>
      <button type="button" class="link" onclick={() => dropDraft(target)}>{t('editor.draft_discard')}</button>
    </div>
  {/if}
  {#if pending.length}
    <div class="editor-note draft-note">
      <p>{t('editor.drafts_new')}</p>
      <ul class="draft-list">
        {#each pending as d (d.slug)}
          <li>
            <strong>{d.title || t('editor.untitled')}</strong> <code>{area.slug}/{d.slug}</code>
            <span class="muted">· {timeAgo(d.updated_at, locale())}</span>
            <button type="button" class="secondary" onclick={() => recoverNew(d)}>{t('editor.draft_recover')}</button>
            <button type="button" class="link" onclick={() => dropDraft(d.slug)}>{t('editor.draft_discard')}</button>
          </li>
        {/each}
      </ul>
      <button type="button" class="link" onclick={() => (pending = [])}>{t('editor.drafts_hide')}</button>
    </div>
  {/if}
  {#if draft && continued && !approving}<p class="editor-note" role="status">{t('editor.continued')}</p>{/if}
  {#if contentOnly && !approving}<p class="editor-note">{t('editor.propose_note')}</p>{/if}
  {#if ready}
    <MarkdownEditor bind:this={editor} bind:markdown bind:error {area} {lang} {refs} {render} {upload} onsave={() => save()} {editorMode} {oneditormode}>
      {#snippet options()}
        <label>
          {t('page.lang')}
          <select bind:value={lang}><option value="es">{t('lang.es')}</option><option value="en">{t('lang.en')}</option></select>
        </label>
        {#if !contentOnly}
          <label>
            {t('page.level')}
            <select bind:value={level}>
              {#if !slug}<option value={null}>{t('level.inherit')}</option>{/if}
              {#each levels as n (n)}<option value={n}>{t(`level.${n}`)}</option>{/each}
            </select>
          </label>
        {/if}
      {/snippet}
    {#if !contentOnly}
      <div class="editor-bar editor-meta">
        <label class="editor-icon">
          {t('page.icon')}
          <input form={formId} maxlength="16" placeholder="📘" aria-describedby="icon-hint" bind:value={icon} />
        </label>
        <small id="icon-hint" class="editor-icon-hint">{t('page.icon_hint')}</small>
        <label class="editor-desc">{t('page.description')} <input form={formId} maxlength="200" placeholder={t('page.description_hint')} bind:value={description} /></label>
        <label class="editor-tags">{t('page.tags')} <input form={formId} placeholder={t('page.tags_hint')} aria-describedby="tags-hint" bind:value={tags} />
          {#if tagList.length}
            <span class="chips" id="tags-hint">
              {#each tagList as tg (tg)}<span class="chip" class:chip-bad={!tagOk(tg)}>{tagOk(tg) ? '✓' : '✕'} {tg}</span>{/each}
            </span>
          {:else}<small class="muted" id="tags-hint">{t('page.tags_hint')}</small>{/if}
        </label>
      </div>
    {/if}

    {#if draft?.conflict && draft.page_changes}
      <section class="conflict" aria-labelledby="rebase-title">
        <h2 id="rebase-title">{t('editor.rebase_title', { n: String(draft.current_revision) })}</h2>
        <p class="muted">{t('editor.rebase_body', { n: String(draft.current_revision) })}</p>
        <DiffView lines={draft.page_changes} />
      </section>
    {/if}

    {#if conflict}
      <section class="conflict" role="alert" aria-labelledby="conflict-title">
        <h2 id="conflict-title">{t('editor.conflict_title', { name: conflict.updated_by, n: String(conflict.revision) })}</h2>
        <p class="muted">{t('editor.conflict_body')}</p>
        <div class="conflict-actions">
          <button type="button" class="primary" onclick={keepMine}>{t('editor.conflict_keep_mine')}</button>
          <button type="button" class="secondary" onclick={loadTheirs}>{t('editor.conflict_load_theirs')}</button>
        </div>
        <DiffView lines={conflict.diff} />
      </section>
    {/if}
    </MarkdownEditor>
  {:else if error}<p class="error banner" role="alert">{error}</p>{/if}

  <footer class="editor-foot">
    {#if approving}
      <label>{t('proposals.comment')} <input form={formId} maxlength="2000" placeholder={t('editor.comment_placeholder')} bind:value={comment} /></label>
    {:else}
      <!-- El área puede exigirlo al cambiar una página que existe (§4.3); crear una no lo pide. -->
      {@const needSummary = area.require_change_summary && !!base && !approving}
      <label>
        {needSummary ? t('page.summary_required') : t('page.summary')}
        <input form={formId} maxlength="200" required={needSummary} placeholder={t('editor.summary_placeholder')} bind:value={summary} />
      </label>
    {/if}
  </footer>
</div>

<Dialog title={t('picker.title')} bind:open={picking}>
  <FolderPicker {refs} rootLabel={area.name} bind:path {title} exclude={slug} />
  <p class="picker-result">{t('picker.result')} <code>{area.slug}/{path}</code></p>
  <button type="button" class="primary" onclick={() => (picking = false)}>{t('picker.done')}</button>
</Dialog>
<Dialog title={t('templates.choose')} bind:open={choosing}>
  {#if markdown.trim()}<p class="muted small">{t('templates.replace_note')}</p>{/if}
  <ul class="template-list template-pick">
    {#each templates as tpl (tpl.id)}
      <li>
        <button type="button" class="link" onclick={() => useTemplate(tpl)}>{tpl.name}</button>
        <LevelBadge level={tpl.level} />
        {#if tpl.description}<span class="muted small">{tpl.description}</span>{/if}
      </li>
    {/each}
  </ul>
</Dialog>
{#if !slug && !proposal}
  <SealDialog {area} refs={sealedRefs} path={path.trim()} {title} {markdown} bind:open={sealing} before={dropBeforeSeal} onfail={() => (closed = false)} oncreated={onsealed} />
{/if}
