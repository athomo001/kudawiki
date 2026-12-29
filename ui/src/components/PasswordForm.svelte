<script lang="ts">
  import { api, codeOf, type Me } from '../lib/api';
  import { t, errorText } from '../lib/i18n/index.svelte';
  import { site } from '../lib/site.svelte';

  // Cambio de la contraseña local (SPEC §8.5.2). Un superadmin del directorio también la crea aquí
  // (§8.3.4): como actual vale la de la red.
  let { me, ondone }: { me: Me; ondone?: () => unknown } = $props();

  let current = $state('');
  let next = $state('');
  let repeat = $state('');
  let revokeOthers = $state(true);
  let busy = $state(false);
  let done = $state(false);
  let error = $state('');

  async function save(e: SubmitEvent) {
    e.preventDefault();
    done = false;
    error = '';
    if (next !== repeat) {
      error = t('invite.mismatch');
      return;
    }
    busy = true;
    try {
      await api('POST', '/me/password', { current_password: current, new_password: next, revoke_others: revokeOthers });
      current = next = repeat = '';
      done = true;
      await ondone?.();
    } catch (err) {
      error = errorText(codeOf(err));
    } finally {
      busy = false;
    }
  }
</script>

<form class="setting-fields" onsubmit={save}>
  <!-- El correo oculto ayuda al gestor de contraseñas a saber de qué cuenta es la clave nueva. -->
  <input class="sr-only" type="email" autocomplete="username" value={me.email} readonly tabindex="-1" aria-hidden="true" />
  <label class="field">
    {t(me.auth_source === 'ldap' ? 'profile.password_current_directory' : 'profile.password_current')}
    <input type="password" autocomplete="current-password" required bind:value={current} />
  </label>
  <div class="field-pair">
    <label class="field">
      {t('profile.password_new')}
      <input type="password" autocomplete="new-password" required minlength={site.password_min} bind:value={next} />
    </label>
    <label class="field">
      {t('auth.password_repeat')}
      <input type="password" autocomplete="new-password" required bind:value={repeat} />
    </label>
  </div>
  <label class="check">
    <input type="checkbox" bind:checked={revokeOthers} />
    {t('profile.revoke_others')}
  </label>
  {#if error}<p class="error" role="alert">{error}</p>{/if}
  {#if done}<p role="status" class="notice">{t('profile.password_done')}</p>{/if}
  <p class="form-actions"><button type="submit" class="primary" disabled={busy}>{busy ? t('common.saving') : t('profile.password_submit')}</button></p>
</form>
