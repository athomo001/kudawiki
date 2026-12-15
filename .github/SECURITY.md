# Seguridad de Kudawiki

Kudawiki guarda documentación interna, con áreas aisladas entre sí y documentos sellados cifrados.
Una falla de seguridad puede exponer información de otra área o de un sellado, así que se trata
antes que cualquier otro trabajo.

## Cómo reportar una vulnerabilidad

**No abras un issue ni un PR público.** Escribe al dueño del repositorio por un canal privado.

Incluye, si puedes:

- la versión (la etiqueta `vX.Y.Z` o el commit) y cómo está instalada (Docker o systemd);
- qué se puede hacer y quién puede hacerlo: un lector, un editor, alguien sin sesión, alguien de
  otra área;
- los pasos para reproducirlo, o una prueba de concepto contra una instalación propia;
- si involucra datos reales, **no los incluyas**: describe el tipo de dato.

## Qué pasa después

| Paso | Plazo objetivo |
| :--- | :--- |
| Acuse de recibo | 3 días hábiles |
| Corrección de una vulnerabilidad **crítica** | 7 días |
| Corrección de una vulnerabilidad **alta** | 30 días |
| Media o baja | En la próxima versión |

Es **crítica** si alguien sin cuenta o de otra área lee o cambia contenido que no le corresponde,
si se puede descifrar un sellado sin su contraseña o, en los que se abren con la sesión, sin ser su autor, o si se puede tomar una
cuenta de administración. Es **alta** si quien ya tiene cuenta supera su nivel dentro de su área,
si una ruta, una búsqueda o un aviso delata que existe algo que no ve, o si se salta el
segundo factor.

La corrección sale como versión nueva. Sus notas dicen que trae un arreglo de seguridad, a quién
afecta y qué hacer; el detalle técnico se publica cuando las instalaciones hayan podido
actualizar.

## Versiones con soporte

Solo la última versión `1.x`. Se puede saltar de cualquier `1.x` a la última.

## Qué se cifra

Algoritmos estándar, de la librería oficial de Go (`golang.org/x/crypto`); nada inventado.

| Qué | Cómo | Con qué llave |
| :--- | :--- | :--- |
| Documentos sellados: contenido, historial y archivos | XChaCha20-Poly1305 | Una llave propia por documento, que se guarda solo envuelta (las tres filas siguientes) |
| La llave del sellado, para quien sabe su contraseña | XChaCha20-Poly1305 | Derivada de la contraseña del documento con Argon2id (64 MiB, 3 pasadas) |
| La llave del sellado, para la bóveda de cada persona | X25519 (caja anónima de NaCl) | Un par de llaves por persona; la privada va cifrada con su clave de bóveda |
| La llave del sellado que se abre con la sesión del autor, sin contraseña | XChaCha20-Poly1305 | `master.key`. Quien controle el servidor y esa llave podría abrirlo; uno con contraseña, no |
| Secretos guardados: 2FA, contraseñas de SMTP y LDAP, correos en cola | XChaCha20-Poly1305 | `master.key` |
| Copia de respaldo fuera del servidor (S3, `.enc`) | XChaCha20-Poly1305, por bloques de 1 MiB | `backup.key`, distinta de la `master.key` |
| Contraseñas de las cuentas | No se guardan: solo su hash Argon2id | — |
| Paquete de evidencia para auditores | Firma Ed25519 | Derivada de `master.key` |
| Conexión con el navegador | TLS 1.2 o superior | El certificado de la instalación |

**Lo que no va cifrado:**

- **Las páginas normales** (todo lo que no es sellado) están en `wiki.db` en claro. Dentro de la
  wiki las protege el aislamiento entre áreas, pero quien copie el disco del servidor las lee:
  cifrar el disco del servidor es tarea de quien opera.
- **Los respaldos locales** (`.tar.zst`, también los que se descargan desde el panel) traen esas
  páginas en claro. Los sellados y los secretos siguen cifrados adentro, porque ya lo están en la
  base. Hay que guardarlos como se guarda la base.

`master.key` y `backup.key` nunca van en la base ni en los respaldos. Para restaurar un respaldo en
otra instalación hace falta la `master.key` de origen
([cómo](../manual/INSTALAR.md#pasar-la-wiki-a-otro-servidor)).

## Verificar lo que se descarga

Cada release trae los binarios, el SBOM (`kudawiki-sbom.cdx.json`, CycloneDX), `SHA256SUMS`
firmado con cosign sin llave (`SHA256SUMS.sigstore.json`) y la imagen firmada en `ghcr.io`, con el
SBOM adjunto. Cómo comprobar la firma de la imagen está en
[INSTALAR.md](../manual/INSTALAR.md#3-bajar-la-imagen-y-verificar-su-firma).

## Lo que ya revisa la propia wiki

`kudawiki doctor --security` revisa permisos de archivos, dónde está la MASTER_KEY, TLS, admins
sin segundo factor, que exista un superadmin local para emergencias y los respaldos.
