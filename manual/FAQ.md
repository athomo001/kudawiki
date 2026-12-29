# Preguntas frecuentes

**Documentos sellados:**
[quién los ve](#quién-puede-ver-un-documento-sellado) ·
[olvidé la contraseña](#olvidé-la-contraseña-de-un-sellado) ·
[olvidé la clave de bóveda](#olvidé-mi-clave-de-bóveda) ·
[si me voy de la empresa](#qué-pasa-con-mis-sellados-si-me-voy-de-la-empresa) ·
[si cambio de área](#y-si-solo-cambio-de-área)

**Acceso:**
[página no encontrada](#por-qué-me-dice-que-una-página-no-existe-si-sé-que-existe) ·
[mi espacio personal](#el-superadmin-puede-ver-mi-espacio-personal) ·
[SSO](#se-puede-entrar-con-google-o-microsoft-sso)

**Operación:**
[qué guardar](#qué-tengo-que-guardar-fuera-del-servidor) ·
[la wiki no levanta](#restauré-un-respaldo-de-otro-servidor-funcionaba-y-ahora-la-wiki-no-levanta-qué-pasó) ·
[no guardó el master.key](#el-panel-aceptó-el-masterkey-del-otro-servidor-por-qué-no-lo-guardó) ·
[evitarlo en producción](#cómo-evito-que-me-pase-en-producción) ·
[internet](#necesita-internet) ·
[varios servidores](#puede-correr-en-varios-servidores-a-la-vez) ·
[Wiki.js](#puedo-traer-mi-wikijs) ·
[licencia](#puedo-usarla-y-modificarla-en-mi-empresa)

## Documentos sellados

### ¿Quién puede ver un documento sellado?

Su autor y las personas a las que les dio acceso, una por una. Ni los admins ni el superadmin lo
pueden abrir desde la wiki, y tampoco sale en la búsqueda.

La diferencia está en quien controla el servidor. Un sellado **con contraseña** no lo puede abrir.
Uno que se abre **con la sesión**, sí podría, con la llave maestra. Para lo más delicado, usar
contraseña.

### ¿Qué contraseña pide?

La que elige el autor al sellar, de 6 caracteres como mínimo y distinta de la de su cuenta.
Mientras más larga, más cuesta adivinarla si alguien roba la base.

La contraseña de la cuenta es otra cosa: pide 10 caracteres, o el mínimo que fije el superadmin.

### Olvidé la contraseña de un sellado

No se recupera. Nadie la guarda y nadie la puede restablecer. Si otra persona tiene acceso, lo
sigue abriendo con su clave de bóveda y puede copiar el contenido. Si no, el documento se perdió.

### Olvidé mi clave de bóveda

Es la clave con que abres lo que otros te compartieron. En *Mi perfil* pones una nueva, pero los
sellados que te habían compartido con la anterior ya no se abren: sus autores tienen que volver a
compartirlos.

Si **heredaste** un sellado con contraseña, su autor ya no está para compartirlo de nuevo. Sin la
clave de bóveda ni la contraseña del documento, ese sellado se pierde.

### ¿Qué pasa con mis sellados si me voy de la empresa?

Depende de si los habías compartido:

| El sellado | Qué pasa |
| :--- | :--- |
| Lo compartiste y alguien lo puede **editar** | Pasa a ser de la primera de esas personas, en el orden en que compartiste |
| Lo compartiste solo para **leer** | Pasa a ser de la primera persona que lo puede leer |
| No lo compartiste | **Se borra**: nadie más lo podía abrir |

- **Quien lo hereda queda como dueño completo**: lo edita, lo comparte y lo borra. La wiki le avisa.
- **Las demás personas conservan el acceso que tenían.**
- **Los admins no ganan acceso.** Solo lo hereda alguien que ya lo podía abrir.
- **Si quien hereda no es del área**, el documento se muda a su espacio personal con sus archivos.
- **Las cuentas desactivadas no heredan**: se pasa a la siguiente persona.

Ocurre cuando se **completa** la baja, sea a mano o por el directorio (LDAP, Active Directory). Por
defecto hay 30 días de gracia; el admin también puede hacerla inmediata. Si la cuenta se reactiva
antes, no cambia nada.

Si un sellado tiene que sobrevivir a tu salida, **compártelo antes con alguien**.

*Por qué es así (decidido el 2026-12-15):* antes, los sellados de quien se iba se borraban aunque
otras personas los estuvieran usando. Entregárselos a un admin rompería la promesa de que los
admins no los ven. Por eso el permiso se traspasa entre quienes ya lo tenían.

### ¿Y si solo cambio de área?

No pasa nada. Los sellados son de la persona, no del área: los sigues abriendo, editando y
compartiendo, y quienes tenían acceso lo conservan.

### ¿Y si se borra el área?

Sus sellados se borran con ella al terminar el plazo, de 30 días por defecto. A quien tiene acceso
a uno sin ser del área se le avisa antes por correo.

## Acceso

### ¿Por qué me dice que una página no existe, si sé que existe?

Porque no tienes acceso. Kudawiki responde igual ante lo que no existe y lo que no puedes ver: decir
"no tienes permiso" ya revelaría que hay algo ahí. Pídele acceso al admin del área.

### ¿El superadmin puede ver mi espacio personal?

Sí, en modo auditoría: solo lectura, confirmando antes su identidad, y cada cosa que abre queda
registrada. Los sellados que tengas ahí no los puede abrir.

### Si se cae el directorio (LDAP o AD), ¿quién puede entrar?

Quien ya tenía la sesión abierta sigue trabajando hasta que venza (12 horas sin uso, o 7 días).
No se le quitan sus áreas. Nadie que dependa del directorio puede iniciar una sesión nueva ni
confirmar su identidad. Entran las cuentas locales y los superadmins, que además tienen una
contraseña de la wiki para este caso.

### ¿Se puede entrar con Google o Microsoft (SSO)?

Todavía no. Hoy se entra con cuentas locales, LDAP o Active Directory. OIDC y SAML están en
[lo que viene](FASES.md).

## Operación

### ¿Qué tengo que guardar fuera del servidor?

Tres cosas, en lugares distintos:

1. **Los respaldos.** Los diarios quedan en el mismo volumen que los datos; si se pierde el
   servidor, se pierden juntos. Se configura un destino S3 o se copian afuera.
2. **`master.key`.** Sin ella no se abren los secretos guardados ni los sellados que se abren con la
   sesión. No va dentro de los respaldos.
3. **`backup.key`**, si se usa la copia externa cifrada. Sin ella esa copia no sirve.

Cómo sacar la llave: [INSTALAR.md](INSTALAR.md#pasar-la-wiki-a-otro-servidor).

### ¿Un respaldo de otro servidor sirve en este?

Sí, con el `master.key` de **ese** servidor. El panel lo pide al restaurar y convierte el respaldo a
la llave de este. [Paso a paso](INSTALAR.md#pasar-la-wiki-a-otro-servidor).

### Restauré un respaldo de otro servidor, funcionaba, y ahora la wiki no levanta. ¿Qué pasó?

Lo más probable es que se hayan borrado los volúmenes de Docker, `kudawiki_data` y `kudawiki_keys`:
desde *Volumes* en Docker Desktop o con `docker compose down -v`. Ahí viven la base, los respaldos
locales y la llave maestra. Al levantarla de nuevo, Docker los crea **vacíos**, y la wiki no tiene
con qué arrancar.

Para confirmarlo, en la carpeta del `compose.yaml`:

```sh
docker compose logs --tail 5 kudawiki
```

Si dice `there is no wiki here`, es eso. Se arregla así:

1. Crear la instalación de nuevo y arrancarla:

   ```sh
   docker compose stop
   docker compose run --rm init
   docker compose up -d
   ```

2. Entrar y, en *Administración → Respaldos*, subir el respaldo y restaurarlo.
3. Elegir el `master.key` del servidor **de donde salió ese respaldo** cuando el panel lo pida.

Sin un respaldo guardado fuera de Docker, esos datos no se recuperan. Si el mensaje es otro,
[esta tabla](INSTALAR.md#si-la-wiki-no-arranca) dice qué hacer con cada uno.

### El panel aceptó el `master.key` del otro servidor. ¿Por qué no lo guardó?

Porque no hace falta. Lo usa una sola vez, para convertir el respaldo a la llave de **este**
servidor, y después lo descarta. Desde ahí la wiki arranca siempre con su propia llave, así que la
que hay que guardar fuera es la de este servidor:

```sh
docker cp kudawiki:/keys/master.key .
```

Los respaldos que se hicieron en el otro servidor siguen necesitando la llave de allá.

### ¿Cómo evito que me pase en producción?

- **No borrar los volúmenes.** Reiniciar, actualizar o borrar el contenedor no los toca;
  `docker compose down` tampoco. Solo los borra `down -v` o hacerlo a mano.
- **Tener fuera del servidor** un respaldo reciente y el `master.key`
  ([qué guardar](#qué-tengo-que-guardar-fuera-del-servidor)).

### ¿Cómo actualizo, y cómo vuelvo atrás?

`docker compose pull && docker compose up -d`. Antes de cambiar la base, la wiki la respalda sola.
El detalle, también para volver a la versión anterior, está en [INSTALAR.md](INSTALAR.md#actualizar).

### ¿Necesita internet?

No. Las fuentes, los íconos y las librerías van adentro. Solo hace falta para bajar la imagen, y
para lo que se configure hacia afuera, como el correo o un destino S3.

### ¿Puede correr en varios servidores a la vez?

No. Es un solo contenedor con su propia base SQLite. La continuidad se cubre con respaldos y
restauración.

### ¿Puedo traer mi Wiki.js?

Sí, desde Wiki.js 2.x o desde una carpeta Markdown, con `kudawiki import`. Con `--dry-run` muestra
qué importaría, sin cambiar nada.

### ¿Puedo usarla y modificarla en mi empresa?

Sí. La licencia es [AGPL-3.0](../LICENSE). Si ofreces una versión **modificada** a otras personas
por la red, tienes que entregarles su código fuente.
