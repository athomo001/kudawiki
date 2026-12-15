# Instalar Kudawiki

Kudawiki corre en **un solo contenedor Docker**, con la base de datos y la interfaz adentro: no hace
falta base de datos, proxy ni servicio aparte, ni internet. Cada versión publica una imagen firmada
en `ghcr.io/athomo001/kudawiki` para Linux amd64 y arm64.

## Elegir cómo instalar

| Forma | Para qué | Dónde quedan los archivos |
| :--- | :--- | :--- |
| **[Docker, sin clonar](#1-bajar-los-archivos)** (recomendada) | Producción en Linux | Una carpeta que creas tú (`/opt/kudawiki`), con `compose.yaml` y `.env` bajados del release |
| [Docker en Windows](#en-windows) | Probar en un PC | Igual: una carpeta que creas tú |
| [Docker desde el código fuente](#desde-el-código-fuente) | Probar cambios que todavía no tienen versión | La carpeta `deploy/` del repositorio clonado |
| [systemd, sin Docker](#con-systemd-sin-docker) | Servidores donde no hay Docker | `/usr/local/bin/kudawiki` y `/etc/kudawiki/` |

> [!IMPORTANT]
> Todos los comandos `docker compose` de este manual se corren **en la carpeta donde está
> `compose.yaml`**: la que creaste, o `deploy/` si clonaste el repositorio. En otra carpeta Docker
> responde `no configuration file provided`.

**Se necesita:** Docker Engine con Compose v2 (`docker compose version`), un nombre con TLS para
entrar desde la red (paso 5) y la hora del servidor sincronizada por NTP.

## 1. Bajar los archivos

Los archivos del último [release](https://github.com/athomo001/kudawiki/releases): cada versión
los adjunta, así que esta dirección siempre da los de la versión más nueva.

```sh
sudo mkdir -p /opt/kudawiki && sudo chown "$USER" /opt/kudawiki && cd /opt/kudawiki
curl -fsSLO https://github.com/athomo001/kudawiki/releases/latest/download/compose.yaml
curl -fsSL https://github.com/athomo001/kudawiki/releases/latest/download/env.example -o .env
chmod 600 .env
```

## 2. Configurar `.env`

| Variable | Qué poner |
| :--- | :--- |
| `KUDAWIKI_VERSION` | `1` toma la última 1.x en cada `pull`; `1.0.0` deja la versión fija hasta que se cambie aquí ([versiones](#versiones)). |
| `KUDAWIKI_BASE_URL` | La dirección con que se entra, con `https://` (`https://wiki.empresa.cl`). Fuera de `localhost`, con `http://` la wiki no arranca. |
| `KUDAWIKI_TRUST_PROXY` | `true` con un proxy inverso delante (paso 5). |
| `KUDAWIKI_PORT` | Puerto del servidor, `8080` si se omite. Cambiarlo si otro contenedor ya lo usa; dentro del contenedor sigue siendo 8080. |
| `KUDAWIKI_BIND`, `KUDAWIKI_TLS_*` | Solo para el TLS en la propia wiki, sin proxy (paso 5). |
| `KUDAWIKI_INIT_EMAIL`, `KUDAWIKI_INIT_NAME` | El primer superadmin. La contraseña no va aquí: se pide por consola. |

Lo demás (correo, directorio LDAP o Active Directory, respaldos fuera del servidor, marca de la
empresa) se configura después desde *Administración*. Todo lo que está en `.env` llega al
contenedor, así que cualquier variable `KUDAWIKI_*` de la configuración se fija ahí sin tocar
`compose.yaml`.

## 3. Bajar la imagen y verificar su firma

```sh
docker compose pull
```

Antes del primer arranque, comprobar con [cosign](https://docs.sigstore.dev/cosign/system_config/installation/)
que la imagen la firmó el flujo de release de este repositorio y no otra persona:

```sh
cosign verify ghcr.io/athomo001/kudawiki:1 \
  --certificate-identity-regexp '^https://github.com/athomo001/kudawiki/\.github/workflows/release\.yml@refs/tags/v' \
  --certificate-oidc-issuer https://token.actions.githubusercontent.com > /dev/null && echo "firma ok"
```

La firma es del contenido de la imagen, así que vale para cualquiera de sus nombres (`1.0.0`, `1`,
`latest`). Con `verify-attestation --type cyclonedx` y los mismos parámetros se obtiene su SBOM.

Si `pull` responde `denied`, el paquete está privado en GitHub. Quien administra el repositorio lo
abre una sola vez (*perfil → Packages → kudawiki → Package settings → Change visibility → Public*),
o cada servidor entra con un token de solo lectura (`read:packages`):
`echo "$TOKEN" | docker login ghcr.io -u <usuario> --password-stdin`.

## 4. Crear la instalación y arrancar

```sh
docker compose run --rm init   # crea la base, la llave maestra y el superadmin; pide la contraseña (10 caracteres o más)
docker compose up -d
docker compose ps              # STATUS tiene que llegar a "healthy"
docker compose exec kudawiki /kudawiki version
```

`init` se corre una sola vez: con una base ya creada se niega.

**Si `up` falla con `ports are not available`** (en Windows: `bind: Solo se permite un uso de cada
dirección de socket`), otro programa ya usa el puerto 8080. En `.env`, cambiar `KUDAWIKI_PORT` a uno
libre y poner el mismo en `KUDAWIKI_BASE_URL` (por ejemplo `KUDAWIKI_PORT=8090` y
`KUDAWIKI_BASE_URL=http://localhost:8090`), y repetir `docker compose up -d`. Quién lo ocupa:
`ss -ltnp | grep :8080` en Linux, `netstat -ano | findstr :8080` en Windows.

**La llave maestra hay que sacarla del servidor ahora.** Queda en el volumen `kudawiki_keys`, y sin
ella los documentos sellados sin contraseña y los secretos guardados no se recuperan, ni siquiera desde un
respaldo (los respaldos no la llevan, a propósito). Lo recomendado es repartirla en partes entre
personas distintas, de modo que cualquiera 3 de 5 la reconstruyan:

```sh
docker compose exec kudawiki /kudawiki masterkey split --shares 5 --threshold 3
```

O guardar el archivo entero, fuera del servidor: `docker cp kudawiki:/keys/master.key .` lo copia
a la carpeta actual, y de ahí se lleva con `scp` o WinSCP. Es un archivo, no una contraseña, y la
wiki no lo deja descargar: hace falta también para [pasar la wiki a otro servidor](#pasar-la-wiki-a-otro-servidor).

Después: entrar con el superadmin, activar el segundo factor en *Mi perfil* y correr
`docker compose exec kudawiki /kudawiki doctor --security` para ver qué falta.

## 5. Publicarla con TLS

El contenedor escucha solo en `127.0.0.1:8080` del servidor (o el `KUDAWIKI_PORT` de `.env`): desde la red se llega por un proxy
inverso en la misma máquina, que termina el TLS. Con [Caddy](https://caddyserver.com), que obtiene
el certificado solo:

```caddyfile
wiki.empresa.cl {
    reverse_proxy 127.0.0.1:8080
}
```

En `.env`, `KUDAWIKI_BASE_URL=https://wiki.empresa.cl` y `KUDAWIKI_TRUST_PROXY=true`, y luego
`docker compose up -d`. Con nginx o Traefik vale lo mismo: el proxy tiene que mandar
`X-Forwarded-For` y `X-Forwarded-Proto`. Sin proxy delante, `KUDAWIKI_TRUST_PROXY` va en `false`;
si no, cualquiera podría inventar su IP.

**Sin proxy, con el TLS de la propia wiki.** Se ponen `cert.pem` (con la cadena) y `key.pem` en
una carpeta `tls/` junto a `compose.yaml` (en un clon, `deploy/tls/`), la llave legible para el usuario del contenedor
(`sudo chown 65532 tls/key.pem && sudo chmod 600 tls/key.pem`), y en `.env`:

```sh
KUDAWIKI_BASE_URL=https://wiki.empresa.cl:8444
KUDAWIKI_BIND=0.0.0.0
KUDAWIKI_PORT=8444
KUDAWIKI_TLS_CERT_FILE=/tls/cert.pem
KUDAWIKI_TLS_KEY_FILE=/tls/key.pem
```

`docker compose up -d` y queda en `https://wiki.empresa.cl:8444`. Para otra carpeta,
`KUDAWIKI_TLS_DIR`. Al renovar el certificado, `docker compose restart kudawiki`.

## Qué trae `compose.yaml`

Un servicio, `kudawiki` (el contenedor se llama igual), y dos volúmenes: `kudawiki_data` (base,
archivos y respaldos) y `kudawiki_keys` (las llaves).

> [!WARNING]
> **Esos dos volúmenes son la wiki.** Apagar el servidor, `docker compose down` o actualizar no los
> tocan. `docker compose down -v`, `docker volume rm`, `docker volume prune -a` o borrarlos en la
> pestaña *Volumes* de Docker Desktop eliminan la base, los respaldos locales y la llave maestra
> juntos, y el siguiente `up` los crea de nuevo, vacíos. Por eso hacen falta, fuera del servidor, un
> respaldo y el `master.key`: en lugares distintos.

Viene endurecido:

- Sistema de archivos de solo lectura salvo `/data`, y `/tmp` en memoria.
- Usuario sin privilegios, sin capacidades (`cap_drop: [ALL]`) y sin escalada (`no-new-privileges`).
  La imagen no tiene shell ni gestor de paquetes.
- La llave montada de solo lectura. Solo `init` la monta con escritura, y no arranca con `up`.
- Topes de 512 MB de memoria y de 512 procesos.
- 60 s para detenerse: un respaldo en curso alcanza a terminar.
- Logs JSON con rotación (5 archivos de 10 MB): `docker compose logs -f kudawiki`.

## Uso diario

Todo se corre en la carpeta del `compose.yaml`. `docker compose exec kudawiki /kudawiki` sin más
lista todos los comandos.

```sh
docker compose exec kudawiki /kudawiki backup                    # respaldar ahora (el diario es a las 03:00)
docker compose exec kudawiki /kudawiki doctor                    # salud del contenido
docker compose exec kudawiki /kudawiki doctor --security         # revisar la instalación
docker compose exec kudawiki /kudawiki audit verify              # la cadena de la auditoría sigue íntegra
docker compose exec kudawiki /kudawiki admin unlock ana@acme.cl  # si nadie puede entrar
```

Los respaldos quedan en `/data/backups`, en el mismo volumen que los datos: sin un destino externo
configurado (*Administración → Respaldos*), copiarlos fuera del servidor es tarea de quien opera.

Para restaurar, lo más simple es el panel: *Administración → Respaldos*, en el respaldo
*Restaurar → Restaurar ahora*. La wiki revisa el respaldo, se reinicia y lo restaura; lo que había
queda guardado en `before-restore-<hora>`. Uno sacado de otro lado se sube con *Elegir archivo y
subir…*. Por consola, con el servicio detenido:

```sh
docker compose stop kudawiki
docker compose run --rm kudawiki restore /data/backups/<archivo>.tar.zst
docker compose up -d
```

### Si la wiki no arranca

`docker compose logs --tail 5 kudawiki` dice qué falta:

| El mensaje dice | Qué pasó | Qué hacer |
| :--- | :--- | :--- |
| `there is no wiki here` | No hay base ni llave: falta `init`, o se borraron los volúmenes | `docker compose stop`, `docker compose run --rm init` y `docker compose up -d`. Si había una wiki, después [restaurar su respaldo](#pasar-la-wiki-a-otro-servidor) con su `master.key` |
| `its master key … is missing` | Está la base, falta la llave | Devolver la llave, como se explica abajo. `init` no sirve: se niega, porque una llave nueva no abre esa base |
| `the database … is missing` | Está la llave, falta la base | `docker compose run --rm kudawiki restore /data/backups/<archivo>.tar.zst` |
| `the master key does not belong to this database` | La llave es de otra instalación | Poner la de esta, como se explica abajo |

**Devolver la llave.** El servicio monta `/keys` de solo lectura, así que `docker cp` no puede
escribir ahí. Con `master.key` en la carpeta actual:

```sh
docker compose stop kudawiki
docker run --rm -v kudawiki_keys:/keys -v "${PWD}:/copia:ro" alpine install -o 65532 -g 65532 -m 400 /copia/master.key /keys/master.key
docker compose up -d
```

Si se repartió en partes, se reconstruye pegando las que hagan falta, una por línea, y una línea vacía:

```sh
docker compose run --rm --entrypoint /kudawiki init masterkey combine
```

Un respaldo de otra wiki restaurado desde el panel no necesita guardar la llave de origen: al
restaurarlo, sus secretos quedan cifrados con la llave de este servidor, y con esa arranca siempre.
El `master.key` que hay que guardar desde entonces es el de este servidor.

## Versiones

[Versionado semántico](https://semver.org/lang/es/): `MAYOR.MENOR.PARCHE`. Cada versión publica en
[Releases](https://github.com/athomo001/kudawiki/releases) los binarios, el SBOM, las sumas
firmadas y unas notas que dicen si trae migraciones de base y si se puede saltar versiones. La
imagen sale con varios nombres:

| Nombre | Apunta a | Para qué |
| :--- | :--- | :--- |
| `1.2.3` | Esa versión, siempre | Producción con actualizaciones decididas a mano. |
| `1.2` | La última `1.2.x` | Solo correcciones. |
| `1` | La última `1.x` | Lo que trae `.env.example`: dentro de una versión mayor se salta sin pasos intermedios. |
| `latest` | La última de todas | Probar. Puede saltar a una versión mayor sin aviso. |

## Actualizar

1. Leer las notas de la versión nueva en Releases.
2. Bajar la imagen y ver qué cambia en la base, sin tocarla:

   ```sh
   docker compose pull   # con una versión fija, cambiar antes KUDAWIKI_VERSION en .env
   docker compose run --rm kudawiki migrate --dry-run
   ```

3. `docker compose up -d`. Al arrancar con migraciones pendientes, la wiki respalda la base
   (`/data/backups/kudawiki-pre-migrate-<fecha>.tar.zst`) y las aplica en una transacción: si una
   falla, no arranca y la base queda como estaba.
4. Si las notas dicen que cambió el `compose.yaml`, bajarlo de la etiqueta nueva como en el paso 1.
   Con un clon del repositorio, `git pull` en vez de bajarlo, y comparar `.env` con
   `.env.example` por si hay variables nuevas (`diff <(cut -d= -f1 .env) <(cut -d= -f1 .env.example)`).
5. `docker compose exec kudawiki /kudawiki version` confirma la versión que quedó corriendo.

**Volver atrás:** sin migraciones, basta con poner la versión anterior en `KUDAWIKI_VERSION` y
`docker compose up -d`. Con migraciones no hay vuelta automática: se restaura el respaldo
`kudawiki-pre-migrate-…` como arriba y después se vuelve a la versión anterior. Una versión vieja
se niega a arrancar contra una base más nueva.

## Pasar la wiki a otro servidor

Para llevar una wiki a otro servidor (o a un equipo de pruebas) con todo, cuentas y contraseñas
incluidas, hacen falta un respaldo y el `master.key` de la wiki de origen. El `master.key` es un
archivo de 32 bytes que crea `init`. No es una contraseña: no se puede inventar ni descargar desde
la wiki. Se copia desde el servidor:

```sh
docker cp kudawiki:/keys/master.key .
```

1. En la de origen: *Administración → Respaldos → Respaldar ahora* y *Descargar*. Copiar su
   `master.key` como arriba.
2. En la de destino, ya instalada con su propio `init`: *Respaldos → Elegir archivo y subir…* y,
   en ese respaldo, *Restaurar → Restaurar ahora*.
3. Como viene de otra instalación, el panel pide el `master.key` de origen: se elige el archivo. La
   wiki re-cifra el respaldo con su propia llave (la de origen se usa en memoria y no se guarda),
   se reinicia y vuelve con todo.
4. Se entra con las cuentas de la de origen. Borrar la copia del `master.key`.

## En Windows

Con Docker Desktop, en PowerShell. Sirve para probar; para producción, Linux.

```powershell
mkdir kudawiki; cd kudawiki
curl.exe -fsSLO https://github.com/athomo001/kudawiki/releases/latest/download/compose.yaml
curl.exe -fsSL https://github.com/athomo001/kudawiki/releases/latest/download/env.example -o .env
notepad .env                   # la URL (http://localhost:8080) y el primer superadmin
docker compose pull
docker compose run --rm init
docker compose up -d
```

`docker cp kudawiki:/keys/master.key .` funciona igual. Si el puerto está ocupado, ver el paso 4.

## Desde el código fuente

Aquí los archivos de Docker ya vienen en el repositorio, en `deploy/`: no se bajan del release, y
los comandos `docker compose` se corren desde esa carpeta. Sirve para correr una imagen armada en la propia máquina, con código que todavía no tiene versión. Solo
hace falta Docker y Git: Node, pnpm y Go corren dentro del build. `docker build` usa el código de
la carpeta actual y no descarga la imagen publicada; `ghcr.io/athomo001/kudawiki:dev` es solo el
nombre que se le pone, el que busca `compose.yaml` con `KUDAWIKI_VERSION=dev`.

```sh
git clone https://github.com/athomo001/kudawiki.git && cd kudawiki
docker build -t ghcr.io/athomo001/kudawiki:dev .   # o make image, que agrega los avisos de licencia
cd deploy
cp .env.example .env           # en PowerShell: Copy-Item .env.example .env
```

En `.env`: `KUDAWIKI_VERSION=dev`, la URL, el puerto y el primer superadmin. Luego, **sin
`pull`** (buscaría `dev` en GitHub):

```sh
docker compose run --rm init   # solo la primera vez
docker compose up -d
```

**Actualizar** una instalación desde el código fuente, desde la raíz del clon:

```sh
git pull                                             # o una versión fija: git fetch --tags && git checkout v1.8.0
docker build -t ghcr.io/athomo001/kudawiki:dev .
cd deploy                                            # comparar .env con .env.example por si hay variables nuevas
docker compose run --rm kudawiki migrate --dry-run   # qué cambia en la base, sin tocarla
docker compose up -d                                 # respalda la base antes de migrar y arranca con la imagen nueva
```

Los datos y las llaves están en los volúmenes y no se tocan al rearmar la imagen. `version` dice
`dev`; para que diga la versión, `docker build --build-arg VERSION=1.8.0 …`.

## Con systemd, sin Docker

Con el binario de [Releases](https://github.com/athomo001/kudawiki/releases)
(`kudawiki-linux-amd64` o `-arm64`) y la unidad [`deploy/kudawiki.service`](../deploy/kudawiki.service),
que ya viene endurecida. Como root:

```sh
useradd --system --home-dir /var/lib/kudawiki --shell /usr/sbin/nologin kudawiki
install -d -o kudawiki -g kudawiki -m 0700 /var/lib/kudawiki
install -d -o kudawiki -g kudawiki -m 0750 /etc/kudawiki
install -m 0755 kudawiki-linux-amd64 /usr/local/bin/kudawiki
```

`/etc/kudawiki/kudawiki.yaml`, lo mínimo:

```yaml
base_url: https://wiki.empresa.cl
listen: 127.0.0.1:8080
trust_proxy: true          # con un proxy delante que termina el TLS; sin proxy, false y tls.cert_file / tls.key_file
```

```sh
sudo -u kudawiki KUDAWIKI_INIT_EMAIL=ti@empresa.cl KUDAWIKI_INIT_NAME="Mesa de TI" \
  /usr/local/bin/kudawiki init --config /etc/kudawiki/kudawiki.yaml
chown root:kudawiki /etc/kudawiki && chmod 0400 /etc/kudawiki/*.key
curl -fsSL https://raw.githubusercontent.com/athomo001/kudawiki/main/deploy/kudawiki.service \
  -o /etc/systemd/system/kudawiki.service
systemctl daemon-reload && systemctl enable --now kudawiki
```

`init` escribe las llaves en `/etc/kudawiki`, por eso esa carpeta es del usuario `kudawiki` hasta
ese paso; después queda de solo lectura. Los datos quedan en `/var/lib/kudawiki`. La consola es
el mismo binario: `sudo -u kudawiki kudawiki <comando> --config /etc/kudawiki/kudawiki.yaml`. La
llave maestra es `/etc/kudawiki/master.key`. Para el puerto 443 hace falta el proxy delante: la
unidad no tiene capacidades.

---

Para reportar una vulnerabilidad: [SECURITY.md](../.github/SECURITY.md).
