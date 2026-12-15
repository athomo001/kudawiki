<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/logo/kudawiki-logo-oscuro.svg">
  <img alt="Logo de Kudawiki" src=".github/logo/kudawiki-logo.svg" width="96">
</picture>

# Kudawiki

**La wiki del trabajo.**

<a href="https://github.com/sponsors/athomo001"><img src="https://img.shields.io/badge/Sponsor-GitHub%20Sponsors-ea4aaa?style=for-the-badge&logo=githubsponsors&logoColor=white" alt="Sponsor en GitHub Sponsors" /></a>

[Releases](https://github.com/athomo001/kudawiki/releases) · [Instalar con Docker](deploy/README.md) · [Seguridad](SECURITY.md) · [Cambios](CHANGELOG.md) · [Fases](FASES.md) · [Licencia](LICENSE)

</div>

> [!NOTE]
> **Camino a v1.0.** Las fases F1 a F8 están construidas y la auditoría interna con pentest no dejó hallazgos altos abiertos. La v1.0.0 sale sola con el próximo push a `main` que pase el CI (ver [Versiones](#versiones)). Antes de instalar en producción, leer [SECURITY.md](SECURITY.md) y el [manual de instalación](deploy/README.md).

## Qué es

Kudawiki es una **wiki corporativa ligera y autocontenida** para organizaciones que necesitan **aislamiento estricto de la información entre áreas** (TI, Finanzas, RRHH…). Cada área es un espacio de trabajo independiente: sus páginas, archivos y búsquedas no existen para quien no es miembro. Todo va en **un solo binario** (backend, SQLite e interfaz) que corre en **un solo contenedor Docker**, sin servicios externos y sin internet.

## Comparación

| | Wiki convencional (tipo MediaWiki) | Wiki.js 2.x | **Kudawiki** |
| :--- | :--- | :--- | :--- |
| **Hecha con** | PHP y una base de datos aparte (MySQL, MariaDB, PostgreSQL) | JavaScript sobre Node.js, con Vue, y una base de datos aparte (PostgreSQL recomendado) | **Go + Svelte**, con SQLite adentro: un solo binario en un contenedor, sin internet |
| **Consumo de recursos** | PHP, servidor web y base de datos, cada uno con lo suyo | El proceso ronda 70 MB, pero pide **1 GB de RAM** como mínimo y 2 núcleos, más PostgreSQL aparte | **~45 MB** en reposo, con picos de ~180 MB al iniciar sesiones (cada inicio usa 64 MiB a propósito, para frenar ataques a las contraseñas); sin base de datos aparte |
| **Quién ve qué** | Pensada para que todos lean todo; restringir lectura no es su diseño | Un solo espacio con reglas por ruta o etiqueta: una regla olvidada expone contenido | **Áreas aisladas** más niveles N1–N3; lo que no se puede ver responde igual que lo que no existe, verificado por tests |
| **Contenido muy sensible** | ❌ | ❌ | **Sellados cifrados**: robar la base o los respaldos no los expone |
| **Aprobar cambios** | Con extensiones | ❌ | ✅ Propuestas con aprobación |
| **Vigencia y acuse de lectura** | ❌ | ❌ | ✅ Dueño, revisión periódica, acuse y cuestionarios |
| **Active Directory** | Con extensiones | Grupos solo al iniciar sesión: una baja en AD no se nota si la persona no vuelve | ✅ Sincronización periódica con bajas automáticas y grupos anidados |
| **SSO (OIDC, SAML)** | Con extensiones | ✅ | ⏳ En F9-B |
| **Segundo factor** | Con extensión | TOTP, que activa el admin | ✅ TOTP y passkeys, cada persona los activa |
| **Auditoría** | Registro de cambios | Registro sin cadena de integridad | ✅ Cadena de hashes, syslog y paquete para auditores |
| **Respaldos** | Aparte (base y archivos) | Sincroniza contenido a Git u otros destinos; la base, aparte | ✅ Diarios, cifrados a S3 y con restauración probada sola |
| **Licencia** | GPL-2.0 o posterior | AGPL-3.0 | [AGPL-3.0](LICENSE) |

*Wiki convencional: MediaWiki sin extensiones. Wiki.js: la 2.x estable; la 3.x sigue en beta. Revisado el 2026-12-14. Los números de Wiki.js son los de su documentación; los de Kudawiki se midieron el 2026-12-14 con el binario real, en reposo y después de 900 peticiones (900 usaron 3 s de CPU).*

## Qué hace hoy

### Áreas y permisos

- Áreas con roles de superadmin, admin de área, editor y lector. Lo que no se puede ver responde siempre igual que lo que no existe, sin delatar qué hay.
- Niveles de privacidad N1 a N3 por página: un nivel alto lee los de abajo, nunca al revés. *¿Quién puede ver esto?* lo muestra antes de publicar.
- Artículos compartidos entre áreas, con aprobación del área de origen.
- Ciclo de vida de las áreas (archivar, desactivar, borrar con gracia) y traslado de páginas entre áreas.

### Escribir y leer

- Editor Markdown y editor visual, con autoguardado, aviso de edición simultánea y plantillas.
- Markdown extendido: avisos, pestañas, pasos, fórmulas, diagramas Mermaid y texto oculto.
- Historial con diferencias y reversión, papelera, enlaces internos con *qué enlaza aquí*, etiquetas y árbol que se ordena arrastrando.
- **Propuestas**: un cambio se propone y su responsable lo aprueba, lo rechaza o lo ajusta.
- Espacio personal para borradores privados y publicación a un área.
- Vigencia con revisión periódica, acuse de lectura y cuestionarios.
- Búsqueda de texto completo dentro de lo que cada persona puede ver: raíces en español e inglés, tildes, filtros y *¿quisiste decir?*.

### Documentos sellados

- Cifrados con una contraseña propia del documento, distinta de la de la cuenta, junto con sus archivos.
- Bóveda personal, acceso de emergencia con la llave maestra (auditado y avisado al autor) y marca de agua en lo más sensible.

### Identidad

- Cuentas locales, LDAP y Active Directory (AD, Samba AD, OpenLDAP, FreeIPA, 389 DS) con sincronización y bajas automáticas. Una cuenta creada a mano que después entra con el directorio pasa a ser de él con todo su contenido; el superadmin conserva su contraseña local y entra con las dos.
- Segundo factor con TOTP o passkeys, sesiones visibles y recuperación de contraseña por correo.
- Condiciones de uso que cada persona acepta al entrar, con registro de quién y cuándo.

### Administración

- Auditoría con cadena de hashes, copia a syslog y paquete de evidencia para auditores.
- Respaldos diarios con retención, copia cifrada a S3 y restauración que se prueba sola cada semana. Desde el panel se respalda, se descarga y se borra.
- Salud del contenido, `doctor --security`, métricas para Prometheus.
- Importa Wiki.js 2.x y carpetas Markdown; exporta un área completa.
- Marca de la empresa, modos claro, oscuro y rosa, interfaz en español e inglés, y fuentes de lectura accesibles.

## Instalar

Desde la imagen publicada en GitHub, sin clonar ni compilar. Se necesita Docker con Compose v2 en Linux (amd64 o arm64):

```sh
mkdir kudawiki && cd kudawiki   # carpeta donde quedan compose.yaml y .env
curl -fsSLO https://github.com/athomo001/kudawiki/releases/latest/download/compose.yaml
curl -fsSL https://github.com/athomo001/kudawiki/releases/latest/download/env.example -o .env
chmod 600 .env                 # poner la URL y el correo y el nombre del primer superadmin
docker compose pull
docker compose run --rm init   # pide la contraseña: no se guarda en ningún archivo
docker compose up -d
```

En Windows (PowerShell, con Docker Desktop) o desde un clon del repositorio, los mismos pasos desde la carpeta `deploy/`:

```powershell
cd deploy
Copy-Item .env.example .env    # poner la URL y el correo y el nombre del primer superadmin
docker compose pull
docker compose run --rm init   # pide la contraseña: no se guarda en ningún archivo
docker compose up -d
```

**Si `up` falla con `ports are not available` o `bind: Solo se permite un uso de cada dirección de socket`**, otro programa ya usa el puerto 8080. En `.env`, cambiar `KUDAWIKI_PORT` a uno libre y poner el mismo en `KUDAWIKI_BASE_URL` (por ejemplo `KUDAWIKI_PORT=8090` y `KUDAWIKI_BASE_URL=http://localhost:8090`), y repetir `docker compose up -d`. Para ver quién lo ocupa: `netstat -ano | findstr :8080` en Windows, `ss -ltnp | grep :8080` en Linux.

Queda en <http://localhost:8080> (o en el puerto elegido). Para usarla en red se publica con TLS detrás de un proxy inverso, y la llave maestra se guarda fuera del servidor: sin ella, los documentos sellados no se pueden abrir. El manual completo, con la verificación de la firma, el proxy, la llave y cómo actualizar, está en **[deploy/README.md](deploy/README.md)**.

La instalación trae el área **General**, para lo que toda la empresa tiene que leer: toda cuenta es lectora, también las que se creen después, y quien hizo `init` es su admin.

### Desde el código fuente

Con la imagen armada en la propia máquina en vez de la publicada: para probar cambios que todavía no tienen versión. Solo hace falta Docker; Node, pnpm y Go corren dentro del build. `docker build` arma la imagen con el código de la carpeta actual (el `.` del final) y no descarga nada: `ghcr.io/athomo001/kudawiki:dev` es solo el nombre que se le pone, el mismo que busca `compose.yaml` con `KUDAWIKI_VERSION=dev`.

```sh
git clone https://github.com/athomo001/kudawiki.git && cd kudawiki
docker build -t ghcr.io/athomo001/kudawiki:dev .   # o make image (agrega los avisos de licencia)
cd deploy
cp .env.example .env           # en PowerShell: Copy-Item .env.example .env
```

En `.env`, `KUDAWIKI_VERSION=dev` (la imagen recién armada) además de la URL, el puerto y el primer superadmin. Luego, sin `pull`, que buscaría `dev` en GitHub:

```sh
docker compose run --rm init   # solo la primera vez
docker compose up -d
```

Después de cada cambio en el código: `docker build -t ghcr.io/athomo001/kudawiki:dev .` desde la raíz y `docker compose up -d` desde `deploy/`, que recrea el contenedor con la imagen nueva y conserva los datos.

### Actualizar

En la carpeta donde está el `compose.yaml`:

```sh
docker compose pull                                  # la imagen nueva
docker compose run --rm kudawiki migrate --dry-run   # qué cambia en la base, sin tocarla
docker compose up -d                                 # respalda la base antes de migrar y arranca
docker compose exec kudawiki /kudawiki version       # confirmar la versión
```

Si instalaste desde un clon del repositorio (por ejemplo `/opt/kudawiki`), antes de esos pasos trae el `compose.yaml` y el `.env.example` nuevos con `git pull` y, desde la carpeta `deploy/`, compara tu `.env` con `.env.example` por si hay variables nuevas. Leer las notas de la versión en [Releases](https://github.com/athomo001/kudawiki/releases) antes de actualizar; cómo volver atrás está en [deploy/README.md](deploy/README.md#actualizar).

Si la instalación es **desde el código fuente** (imagen `dev`), no hay `pull`: se trae el código nuevo y se vuelve a armar la imagen. Desde la raíz del clon:

```sh
git pull                                             # o una versión fija: git fetch --tags && git checkout v1.7.0
docker build -t ghcr.io/athomo001/kudawiki:dev .     # arma la imagen con el código nuevo
cd deploy                                            # comparar .env con .env.example por si hay variables nuevas
docker compose run --rm kudawiki migrate --dry-run   # qué cambia en la base, sin tocarla
docker compose up -d                                 # respalda la base antes de migrar y arranca con la imagen nueva
```

En PowerShell son los mismos comandos. Los datos y las llaves están en los volúmenes y no se tocan al rearmar la imagen. `version` dice `dev`; para que diga la versión, `docker build --build-arg VERSION=1.7.0 …`.

El contenedor se llama `kudawiki` y viene endurecido: solo lectura, sin privilegios ni capacidades, la llave montada aparte y de solo lectura, con límites de memoria y de procesos.

## Versiones

[Versionado semántico](https://semver.org/lang/es/), automático. Cuando un push a `main` pasa el CI, [`tag.yml`](.github/workflows/tag.yml) mira los commits desde la última versión:

| Commit | Versión |
| :--- | :--- |
| `feat!: …` o `BREAKING CHANGE:` en el cuerpo | Mayor: `1.4.2` → `2.0.0` |
| `feat: …` | Menor: `1.4.2` → `1.5.0` |
| `fix: …`, `perf: …` | Parche: `1.4.2` → `1.4.3` |
| `docs:`, `chore:`, `ci:`, `test:`, `refactor:` | No genera versión |

Cada versión publica un [release](https://github.com/athomo001/kudawiki/releases) con los binarios Linux, el SBOM, las sumas firmadas y unas notas que dicen si trae migraciones y si se puede saltar versiones. La imagen sale firmada en `ghcr.io/athomo001/kudawiki` como `1.4.2`, `1.4`, `1` y `latest`; `.env.example` usa `1`, que se actualiza dentro de la misma versión mayor sin pasos intermedios. `kudawiki version` dice qué versión corre.

## Operación

La consola va dentro del contenedor: `docker compose exec kudawiki /kudawiki <comando>`, y sin comando lista todos. Los de uso diario, respaldar y restaurar, están en [deploy/README.md](deploy/README.md#uso-diario):

```sh
docker compose exec kudawiki /kudawiki backup                        # respaldar ahora (el diario es a las 03:00)
docker compose exec kudawiki /kudawiki doctor --security             # revisar la instalación
docker compose exec kudawiki /kudawiki ldap sync --dry-run           # qué haría la sincronización con el directorio
docker compose exec kudawiki /kudawiki admin unlock ana@acme.cl      # si nadie puede entrar
docker compose exec kudawiki /kudawiki admin set-password ana@acme.cl
```

La marca de la empresa, el correo, el directorio LDAP o Active Directory y los respaldos fuera del servidor se configuran en *Administración*, con vista previa o prueba antes de guardar. Para reportar una vulnerabilidad: [SECURITY.md](SECURITY.md).

## Desarrollo

| Capa | Tecnología |
| :--- | :--- |
| Backend | Go (librería estándar + `chi`, `log/slog`) |
| Markdown | `goldmark` + `bluemonday` + `chroma`; editor visual Milkdown |
| Base de datos | SQLite en WAL + FTS5 (`modernc.org/sqlite`, sin CGO) |
| Frontend | Svelte 5 + Vite, embebido con `go:embed`; Node 26 LTS y pnpm solo para el build |
| Distribución | Binario único en un solo contenedor Docker; systemd como alternativa |

| Comando | Qué hace |
| :--- | :--- |
| `make test` | Compila la UI con pnpm y corre los tests de Go (con `-race`). |
| `make lint` · `make audit` | gofmt, vet, staticcheck · govulncheck, gosec y `pnpm audit`. |
| `make e2e` | Playwright con Chrome contra el binario real: flujos y accesibilidad. |
| `make image` | La imagen con lo que hay en el disco (`ghcr.io/athomo001/kudawiki:dev`); se prueba con `KUDAWIKI_VERSION=dev` en `deploy/.env`. |
| `make load` | Prueba de carga con 50 000 páginas; deja el resultado en `docs/rendimiento.md`. |
| `sh test/ldap/run.sh` | Pruebas contra Samba AD, OpenLDAP, 389 DS y FreeIPA en contenedores. |

Los mensajes de commit van en español con el prefijo de [Conventional Commits](https://www.conventionalcommits.org/es/) (`feat:`, `fix:`, `docs:`…): ese prefijo decide la versión.

## Estado

| Fase | Estado |
| :--- | :--- |
| F0 · Diseño y especificación | 🟡 En curso |
| F1 · Esqueleto | 🟡 Falta ver el CI verde en GitHub |
| F2 · Wiki con aislamiento | ✅ Hecha |
| F3 · Niveles, auditoría y respaldos | ✅ Hecha |
| F4 · Propuestas y notificaciones | ✅ Hecha |
| F5 · Espacio personal y vigencia | ✅ Hecha |
| F6 · Identidad, AD y 2FA | ✅ Hecha |
| F7 · Documentos sellados | ✅ Hecha |
| F8 · Endurecimiento y v1.0 | ✅ Hecha (la etiqueta v1.0.0 sale con el próximo push) |
| F8-B · Faltantes antes de v1.0 | ✅ Hecha |
| F9 · Hardening (SOC 2, ISO 27701, ISO 27001) | ⚪ Análisis de brechas hecho; los pasos esperan aprobación |
| F10 · Después de v1.0 | ⚪ Comentarios, PDF, gestión documental, MCP… |

cambios en [CHANGELOG.md](CHANGELOG.md).

## El nombre

*Kudawiki* une *kuda* + *wiki*. *Kuda* (también escrita *kudaü* o *küdaw*) significa "trabajo" o "tarea" en mapudungun, la lengua mapuche. De la misma raíz vienen *küdawn* (trabajar) y *küdawfe* (trabajador o trabajadora).

El logo son tres capas apiladas, una por área: cada área de trabajo tiene su propio espacio, separado de las demás.

## Licencia

Copyright (c) 2026 athomo001. Kudawiki se distribuye bajo la [GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0): se puede usar, estudiar, modificar y redistribuir, y quien ofrezca una versión modificada a otras personas por la red tiene que entregarles su código fuente.

Cada versión trae `LICENSE` y `THIRD_PARTY_NOTICES.txt`, con el copyright y la licencia de las librerías de terceros que lleva adentro: como archivos del release y en `/licenses/` dentro de la imagen.
