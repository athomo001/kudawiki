# Desarrollar Kudawiki

## Con qué está hecha

| Capa | Tecnología |
| :--- | :--- |
| Backend | Go (librería estándar + `chi`, `log/slog`) |
| Markdown | `goldmark` + `bluemonday` + `chroma`; editor visual Milkdown |
| Base de datos | SQLite en WAL + FTS5 (`modernc.org/sqlite`, sin CGO) |
| Frontend | Svelte 5 + Vite, embebido con `go:embed`; Node 26 LTS y pnpm solo para el build |
| Distribución | Binario único en un solo contenedor Docker; systemd como alternativa |

## Comandos

| Comando | Qué hace |
| :--- | :--- |
| `make test` | Compila la UI con pnpm y corre los tests de Go (con `-race`). |
| `make lint` · `make audit` | gofmt, vet, staticcheck · govulncheck, gosec y `pnpm audit`. |
| `make e2e` | Playwright con Chrome contra el binario real: flujos y accesibilidad. |
| `make image` | La imagen con lo que hay en el disco (`ghcr.io/athomo001/kudawiki:dev`). Cómo correrla: [INSTALAR.md](../manual/INSTALAR.md#desde-el-código-fuente). |
| `make load` | Prueba de carga con 50 000 páginas. |
| `sh test/ldap/run.sh` | Pruebas contra Samba AD, OpenLDAP, 389 DS y FreeIPA en contenedores. |

Solo pnpm para la interfaz (nunca `npm` ni `yarn`); el único lockfile es `ui/pnpm-lock.yaml`.

## Commits y versiones

Los mensajes de commit van en español con el prefijo de
[Conventional Commits](https://www.conventionalcommits.org/es/). El prefijo decide la versión: cuando
un push a `main` pasa el CI, [`tag.yml`](workflows/tag.yml) mira los commits desde la última
versión y publica la siguiente sola.

| Commit | Versión |
| :--- | :--- |
| `feat!: …` o `BREAKING CHANGE:` en el cuerpo | Mayor: `1.4.2` → `2.0.0` |
| `feat: …` | Menor: `1.4.2` → `1.5.0` |
| `fix: …`, `perf: …` | Parche: `1.4.2` → `1.4.3` |
| `docs:`, `chore:`, `ci:`, `test:`, `refactor:`, `style:` | No publica nada |

Cada versión publica un [release](https://github.com/athomo001/kudawiki/releases) con los binarios
Linux, el SBOM, las sumas firmadas, `compose.yaml`, `env.example` y unas notas que dicen si trae
migraciones. La imagen sale firmada en `ghcr.io/athomo001/kudawiki`.

## Reglas que no se negocian

- Toda consulta de contenido pasa por la capa `repo` con el área y el nivel de quien pide; nada de
  SQL en los handlers.
- Lo que no se puede ver responde 404, igual que lo que no existe: nunca 403. Toda ruta nueva entra
  en la matriz de tests de contención (`TestEveryRouteIsInTheMatrix` falla si falta).
- Sin servicios externos obligatorios ni CDNs: la wiki funciona sin internet.
- Comentarios en español, identificadores en inglés. Lo que ve la persona sale de
  `ui/src/lib/i18n/es.json` y `en.json`.
