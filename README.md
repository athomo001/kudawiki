<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/logo/kudawiki-logo-oscuro.svg">
  <img alt="Logo de Kudawiki" src=".github/logo/kudawiki-logo.svg" width="96">
</picture>

# Kudawiki

**La wiki del trabajo.**

<a href="https://github.com/sponsors/athomo001"><img src="https://img.shields.io/badge/Sponsor-GitHub%20Sponsors-ea4aaa?style=for-the-badge&logo=githubsponsors&logoColor=white" alt="Sponsor en GitHub Sponsors" /></a>

[Instalar](INSTALAR.md) · [Seguridad y cifrado](SECURITY.md) · [Cambios](CHANGELOG.md) · [Releases](https://github.com/athomo001/kudawiki/releases) · [Licencia](LICENSE)

</div>

## Qué es

Kudawiki es una **wiki corporativa ligera y autocontenida** para organizaciones que necesitan **aislamiento estricto de la información entre áreas** (TI, Finanzas, RRHH…). Cada área es un espacio de trabajo independiente: sus páginas, archivos y búsquedas no existen para quien no es miembro. Todo va en **un solo binario** (backend, SQLite e interfaz) que corre en **un solo contenedor Docker**, sin servicios externos y sin internet.

## Comparación

| | Wiki convencional (tipo MediaWiki) | Wiki.js 2.x | **Kudawiki** |
| :--- | :--- | :--- | :--- |
| **Hecha con** | PHP y una base de datos aparte (MySQL, MariaDB, PostgreSQL) | JavaScript sobre Node.js, con Vue, y una base de datos aparte (PostgreSQL recomendado) | **Go + Svelte**, con SQLite adentro: un solo binario en un contenedor, sin internet |
| **Consumo de recursos** | PHP, servidor web y base de datos, cada uno con lo suyo | El proceso ronda 70 MB, pero pide **1 GB de RAM** como mínimo y 2 núcleos, más PostgreSQL aparte | **~45 MB** en reposo, con picos de ~180 MB al iniciar sesiones (cada inicio usa 64 MiB a propósito, para frenar ataques a las contraseñas); sin base de datos aparte |
| **Quién ve qué** | Pensada para que todos lean todo; restringir lectura no es su diseño | Un solo espacio con reglas por ruta o etiqueta: una regla olvidada expone contenido | **Áreas aisladas** más niveles N1–N3; lo que no se puede ver responde igual que lo que no existe, verificado por tests |
| **Documentos que ni el admin ve** | ❌ | ❌ | ✅ **[Sellados](#documentos-sellados)**: cifrados con sus archivos, en su propia sección, con contraseña o con la sesión. Robar la base o los respaldos no los expone |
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

Para lo que no debe ver nadie más: claves, contratos, notas delicadas. **Ni los admins ni el superadmin los pueden ver desde la wiki.**

- **Su propia sección.** Están en **Sellados**, en el menú de cada área, ordenados en carpetas y aparte de las páginas. No salen en la búsqueda.
- **Cifrados con sus archivos** (XChaCha20-Poly1305), también el historial. Los archivos de cada persona van en su propia carpeta.
- **El autor elige cómo se abren:**

  | | Con contraseña | Con la sesión |
  | :--- | :--- | :--- |
  | **Para abrirlo** | La contraseña del documento, distinta de la de la cuenta | Nada más que haber entrado a la wiki |
  | **Quien controle el servidor** | No tiene con qué abrirlo | Podría, con la llave maestra |
  | **Si se olvida la contraseña** | **Se pierde para siempre**: nadie la recupera, solo queda borrarlo | No aplica |

- **Se comparten solo si el autor quiere**, persona por persona; cada una los abre con su bóveda personal. Llevan marca de agua.

**Cómo se hace:** en el menú del área, *Sellados → Sellar documento*. O, al escribir una página nueva, el botón *Sellar documento* del editor: la dirección pasa de `área/ruta` a `área / Sellados / ruta`. Las imágenes se adjuntan con el documento ya sellado, para que queden cifradas.

Qué más se cifra y qué no: [SECURITY.md](SECURITY.md#qué-se-cifra).

### Identidad

- Cuentas locales, LDAP y Active Directory (AD, Samba AD, OpenLDAP, FreeIPA, 389 DS) con sincronización y bajas automáticas. Una cuenta creada a mano que después entra con el directorio pasa a ser de él con todo su contenido; el superadmin conserva su contraseña local y entra con las dos.
- Segundo factor con TOTP o passkeys, sesiones visibles y recuperación de contraseña por correo.
- Condiciones de uso que cada persona acepta al entrar, con registro de quién y cuándo.

### Administración

- Auditoría con cadena de hashes, copia a syslog y paquete de evidencia para auditores.
- Respaldos diarios con retención, copia cifrada a S3 y restauración que se prueba sola cada semana. Desde el panel se respalda, se descarga, se sube, se restaura y se borra.
- Salud del contenido, `doctor --security`, métricas para Prometheus.
- Importa Wiki.js 2.x y carpetas Markdown; exporta un área completa.
- Marca de la empresa, modos claro, oscuro y rosa, interfaz en español e inglés, y fuentes de lectura accesibles.

## Instalar

Se necesita Docker con Compose v2. En Linux:

```sh
mkdir kudawiki && cd kudawiki
curl -fsSLO https://github.com/athomo001/kudawiki/releases/latest/download/compose.yaml
curl -fsSL https://github.com/athomo001/kudawiki/releases/latest/download/env.example -o .env
chmod 600 .env                 # poner la URL y el correo y el nombre del primer superadmin
docker compose pull
docker compose run --rm init   # pide la contraseña del superadmin
docker compose up -d
```

Los comandos `docker compose` se corren siempre en la carpeta donde está `compose.yaml` (aquí, la que se acaba de crear; en un clon del repositorio, `deploy/`). Queda en <http://localhost:8080>. Después, sí o sí:

1. **Sacar la llave maestra del servidor** (`docker cp kudawiki:/keys/master.key .`) y guardarla en
   otro lado. Sin ella no se abren los documentos sellados sin contraseña ni se puede llevar la wiki a otro servidor.
2. Entrar, activar el segundo factor en *Mi perfil* y revisar *Administración → Salud*.
3. Para usarla en red, publicarla con TLS detrás de un proxy.

Todo eso, más Windows, el puerto ocupado, instalar desde el código fuente, actualizar y volver
atrás, está en **[INSTALAR.md](INSTALAR.md)**.

## Uso diario

Casi todo se hace desde *Administración*: marca de la empresa, correo, directorio LDAP o Active
Directory, respaldos (respaldar, descargar, subir y restaurar con un clic) y la auditoría. La
consola es para lo que no se puede hacer desde la web:

```sh
docker compose exec kudawiki /kudawiki admin unlock ana@acme.cl         # nadie puede entrar
docker compose exec kudawiki /kudawiki admin set-password ana@acme.cl   # cambiar una contraseña
docker compose exec kudawiki /kudawiki doctor --security                # revisar la instalación
docker compose exec kudawiki /kudawiki                                  # lista todos los comandos
```

**Actualizar** (en la carpeta del `compose.yaml`; la wiki respalda la base antes de migrar):

```sh
docker compose pull && docker compose up -d
```

## Documentación

| Para | Dónde |
| :--- | :--- |
| Instalar, publicar con TLS, actualizar, respaldos, pasar la wiki a otro servidor | [INSTALAR.md](INSTALAR.md) |
| Qué se cifra y cómo, reportar una vulnerabilidad, verificar las descargas | [SECURITY.md](SECURITY.md) |
| Qué trae cada versión | [CHANGELOG.md](CHANGELOG.md) y [Releases](https://github.com/athomo001/kudawiki/releases) |
| Qué viene | [FASES.md](FASES.md) |
| Desarrollar: stack, comandos, commits y versiones | [CONTRIBUTING.md](CONTRIBUTING.md) |

## El nombre

*Kudawiki* une *kuda* + *wiki*. *Kuda* (también escrita *kudaü* o *küdaw*) significa "trabajo" o "tarea" en mapudungun, la lengua mapuche. De la misma raíz vienen *küdawn* (trabajar) y *küdawfe* (trabajador o trabajadora).

El logo son tres capas apiladas, una por área: cada área de trabajo tiene su propio espacio, separado de las demás.

## Licencia

Copyright (c) 2026 athomo001. Kudawiki se distribuye bajo la [GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0): se puede usar, estudiar, modificar y redistribuir, y quien ofrezca una versión modificada a otras personas por la red tiene que entregarles su código fuente.

Cada versión trae `LICENSE` y `THIRD_PARTY_NOTICES.txt`, con el copyright y la licencia de las librerías de terceros que lleva adentro: como archivos del release y en `/licenses/` dentro de la imagen.
