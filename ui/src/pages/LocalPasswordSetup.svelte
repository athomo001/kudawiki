<script lang="ts">
  import { type Me } from '../lib/api';
  import { t } from '../lib/i18n/index.svelte';
  import { site } from '../lib/site.svelte';
  import Brand from '../components/Brand.svelte';
  import PasswordForm from '../components/PasswordForm.svelte';

  // Un superadmin del directorio sin contraseña local la crea antes de seguir (SPEC §8.3.4): es la
  // que le sirve cuando el directorio no responde.
  let { me, ondone, onlogout }: { me: Me; ondone: () => unknown; onlogout: () => void } = $props();
</script>

<main id="contenido" tabindex="-1" class="login mfa-setup">
  <p class="login-brand"><Brand size={40} /></p>
  <h1>{t('local_password.title')}</h1>
  <p>{t('local_password.body', { email: me.email })}</p>
  <p class="muted">{t('profile.password_hint', { n: String(site.password_min) })}</p>
  <PasswordForm {me} {ondone} />
  <p class="login-alt"><button type="button" class="link" onclick={onlogout}>{t('auth.logout')}</button></p>
</main>
