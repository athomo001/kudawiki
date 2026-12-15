<script lang="ts">
  import { api } from '../lib/api';
  import { t } from '../lib/i18n/index.svelte';
  import Icon from './Icon.svelte';

  // La versión del login del botón de patrocinio: una tarjeta animada bajo el formulario. Mismo
  // estado que la barra; si no carga o ya se desbloqueó, no aparece.
  let status = $state<{ visible: boolean; url: string } | null>(null);
  api<{ visible: boolean; url: string }>('GET', '/sponsor')
    .then((s) => (status = s))
    .catch(() => {});
</script>

{#if status?.visible}
  <aside class="sponsor-card" aria-label={t('sponsor.title')}>
    <span class="sponsor-hearts" aria-hidden="true">
      {#each [0, 1, 2, 3, 4, 5, 6] as i (i)}<span style={`--i:${i}`}><Icon name="heart" size={14 + (i % 3) * 6} /></span>{/each}
    </span>
    <p class="sponsor-card-title"><Icon name="heart" size={20} /> {t('sponsor.title')}</p>
    <p>{t('sponsor.body')}</p>
    <a href={status.url} target="_blank" rel="noopener noreferrer">{t('sponsor.go')}</a>
  </aside>
{/if}
