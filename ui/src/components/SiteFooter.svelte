<script lang="ts">
  import { site } from '../lib/site.svelte';
  import { t } from '../lib/i18n/index.svelte';

  // Pie discreto con la empresa y "Con Kudawiki" (§15.1.1). También sale al imprimir, con el
  // título de la wiki. "Con Kudawiki" enlaza al código fuente: la AGPL-3.0 pide ofrecerlo a quien
  // usa la wiki por la red (sección 13, ADR-0015). noreferrer: GitHub no ve la dirección de la wiki.
  const SOURCE = 'https://github.com/athomo001/kudawiki';
</script>

{#if site.company || site.show_powered_by}
  <footer class="site-footer">
    <span class="print-only">{site.title}</span>
    {#if site.company}<span>{site.company}</span>{/if}
    {#if site.show_powered_by}<a href={SOURCE} target="_blank" rel="noopener noreferrer">{t('site.powered_by')}</a>{/if}
  </footer>
{/if}
