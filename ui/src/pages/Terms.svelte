<script lang="ts">
  import { api, codeOf } from '../lib/api';
  import { t, errorText } from '../lib/i18n/index.svelte';
  import Brand from '../components/Brand.svelte';

  // Quien no aceptó las condiciones de uso vigentes entra solo a esta pantalla (SPEC §8.8): el
  // servidor rechaza lo demás con terms_required. La casilla empieza sin marcar y el botón no
  // sirve hasta marcarla (revisión KC-04).
  let { terms, ondone, onlogout }: { terms: { text: string; rev: string }; ondone: () => void; onlogout: () => void } = $props();

  let agreed = $state(false);
  let busy = $state(false);
  let error = $state('');

  async function accept() {
    busy = true;
    error = '';
    try {
      await api('POST', '/me/terms', { rev: terms.rev });
      ondone();
    } catch (e) {
      error = errorText(codeOf(e));
      // Cambiaron mientras se leían: se muestran las nuevas y hay que volver a marcar.
      if (codeOf(e) === 'terms_changed') {
        agreed = false;
        ondone();
      }
    } finally {
      busy = false;
    }
  }
</script>

<main id="contenido" tabindex="-1" class="login terms">
  <p class="login-brand"><Brand size={40} /></p>
  <h1>{t('terms.title')}</h1>
  <p class="terms-text">{terms.text}</p>
  <label class="check">
    <input type="checkbox" bind:checked={agreed} />
    {t('terms.agree')}
  </label>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  <button type="button" class="primary" disabled={!agreed || busy} onclick={accept}>{t('terms.continue')}</button>
  <p class="login-alt"><button type="button" class="link" onclick={onlogout}>{t('auth.logout')}</button></p>
</main>
