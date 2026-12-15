<script lang="ts">
  import { api } from '../lib/api';
  import { t } from '../lib/i18n/index.svelte';
  import Dropdown from './Dropdown.svelte';
  import Icon from './Icon.svelte';

  // Botón de patrocinio: va hasta que el autor desbloquea esta instalación por consola, y crece un
  // nivel por cada token equivocado (hasta 4). Si el estado no carga, no se muestra: nunca estorba.
  type Status = { visible: boolean; level: number; url: string; instance_id?: string };
  let status = $state<Status | null>(null);
  api<Status>('GET', '/sponsor')
    .then((s) => (status = s))
    .catch(() => {});
</script>

{#if status?.visible}
  <Dropdown label={t('sponsor.title')} class={`topbar-btn sponsor-btn sponsor-lvl-${status.level}`}>
    {#snippet trigger()}<Icon name="heart" size={18} /> <span class="sponsor-label">{t('sponsor.button')}</span>{/snippet}
    <section class="sponsor-panel" aria-label={t('sponsor.title')}>
      <h2>{t('sponsor.title')}</h2>
      <p>{t('sponsor.body')}</p>
      <a class="primary" href={status.url} target="_blank" rel="noopener noreferrer">{t('sponsor.go')}</a>
      {#if status.instance_id}
        <p class="muted small">{t('sponsor.admin_hint')}</p>
        <code class="sponsor-id">{status.instance_id}</code>
      {/if}
    </section>
  </Dropdown>
{/if}
