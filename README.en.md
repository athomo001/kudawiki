<div align="center">

<picture>
  <source media="(prefers-color-scheme: dark)" srcset=".github/logo/kudawiki-logo-oscuro.svg">
  <img alt="Kudawiki logo" src=".github/logo/kudawiki-logo.svg" width="96">
</picture>

# Kudawiki

[Español](README.md) · **English**

**The wiki for work.**

<a href="https://github.com/sponsors/athomo001"><img src="https://img.shields.io/badge/Sponsor-GitHub%20Sponsors-ea4aaa?style=for-the-badge&logo=githubsponsors&logoColor=white" alt="Sponsor on GitHub Sponsors" /></a>

[Screenshots](#screenshots) · [What is encrypted](#what-is-encrypted) · [Configuration](#configuration) · [Install](#install) · [Documentation](#documentation) · [Releases](https://github.com/athomo001/kudawiki/releases) · [License](LICENSE)

</div>

## What it is

Kudawiki is a **lightweight, self-contained corporate wiki** for organizations that need **strict isolation of information between areas** (IT, Finance, HR…). Each area is an independent workspace: its pages, files and searches do not exist for anyone who is not a member. Everything ships in **a single binary** (backend, SQLite and interface) that runs in **a single Docker container**, with no external services and no internet access.

## Screenshots

<img src=".github/capturas/pagina.png" alt="A wiki page: on the left, the area menu with its folders and the Sealed section; in the center, the article with a callout and a table; on the right, its table of contents">

| **The editor**, with live preview | **Dark mode** |
| :---: | :---: |
| <img src=".github/capturas/editor.png" alt="Page editor: Markdown on the left and the preview on the right"> | <img src=".github/capturas/pagina-oscuro.png" alt="The same page in dark mode"> |

*Screenshots use sample data and show the Spanish interface; it is also available in English.* Further down: [sealed documents](#sealed-documents) and [administration](#configuration).

## Comparison

| | Conventional wiki (MediaWiki-like) | Wiki.js 2.x | **Kudawiki** |
| :--- | :--- | :--- | :--- |
| **Built with** | PHP and a separate database (MySQL, MariaDB, PostgreSQL) | JavaScript on Node.js, with Vue, and a separate database (PostgreSQL recommended) | **Go + Svelte**, with SQLite inside: one binary in one container, no internet |
| **Resource usage** | PHP, web server and database, each with its own | The process takes about 70 MB, but it asks for **1 GB of RAM** minimum and 2 cores, plus a separate PostgreSQL | **~45 MB** idle, with peaks of ~180 MB during sign-ins (each one deliberately uses 64 MiB, to slow down password attacks); no separate database |
| **Who sees what** | Designed for everyone to read everything; restricting reads is not part of its design | A single space with rules by path or tag: one forgotten rule exposes content | **Isolated areas** plus levels N1–N3; what you cannot see answers exactly like what does not exist, verified by tests |
| **Documents not even the admin can see** | ❌ | ❌ | ✅ **[Sealed](#sealed-documents)**: encrypted along with their files, in their own section, opened with a password or with the session. Stealing the database or the backups does not expose them |
| **Change approval** | With extensions | ❌ | ✅ Proposals with approval |
| **Review dates and read receipts** | ❌ | ❌ | ✅ Owner, periodic review, read receipts and quizzes |
| **Active Directory** | With extensions | Groups only at sign-in: someone removed from AD goes unnoticed if they never come back | ✅ Periodic sync with automatic offboarding and nested groups |
| **SSO (OIDC, SAML)** | With extensions | ✅ | ⏳ Planned |
| **Second factor** | With an extension | TOTP, enabled by the admin | ✅ TOTP and passkeys, enabled by each person |
| **Audit** | Change log | Log without an integrity chain | ✅ Hash chain, syslog and an evidence package for auditors |
| **Backups** | Separate (database and files) | Syncs content to Git or other targets; the database, separately | ✅ Daily, encrypted to S3, and with restores that test themselves |
| **License** | GPL-2.0 or later | AGPL-3.0 | [AGPL-3.0](LICENSE) |

*Conventional wiki: MediaWiki without extensions. Wiki.js: stable 2.x; 3.x is still in beta. Reviewed on 2026-12-14. The Wiki.js figures come from its documentation; Kudawiki's were measured on 2026-12-14 with the real binary, idle and after 900 requests (900 took 3 s of CPU).*

## What it does today

### Areas and permissions

- Areas with superadmin, area admin, editor and reader roles. What you cannot see always answers like what does not exist, without revealing that something is there.
- Privacy levels N1 to N3 per page: a higher level reads the ones below, never the other way around. *Who can see this?* shows it before you publish.
- Articles shared between areas, with approval from the area they come from.
- Area lifecycle (archive, deactivate, delete with a grace period) and moving pages between areas.

### Writing and reading

- Markdown editor and visual editor, with autosave, simultaneous-edit warnings and templates.
- Extended Markdown: callouts, tabs, steps, formulas, Mermaid diagrams and hidden text.
- History with diffs and rollback, trash, internal links with backlinks, tags (each one is marked valid or not as you type), and a tree you sort by dragging. The path of a new page follows its title, lowercase and hyphenated.
- **Proposals**: someone proposes a change and the person responsible approves it, rejects it or adjusts it.
- Personal space for private drafts, and publishing to an area.
- Review dates, read receipts and quizzes.
- Full-text search within what each person can see: Spanish and English stemming, accents, filters and *did you mean?*.

### Sealed documents

For what nobody else should see: credentials, contracts, sensitive notes. **Neither admins nor the superadmin can see them from the wiki.**

| **When sealing** you choose the path and how it opens | **Closed**, it only shows its path |
| :---: | :---: |
| <img src=".github/capturas/sellar.png" alt="Seal a document dialog: the path, the options to ask for a password or use the open session, and the warning that the password cannot be recovered"> | <img src=".github/capturas/sellado-cerrado.png" alt="A closed sealed document: it shows its path and author, and asks for the password to open it"> |

- **Their own section.** They live under **Sealed**, in each area's menu, organized in folders and apart from the pages. They never show up in search.
- **Encrypted along with their files** (XChaCha20-Poly1305), history included. Each person's files go in their own folder.
- **The author chooses how they open:**

  | | With a password | With the session |
  | :--- | :--- | :--- |
  | **To open it** | The document's password, different from the account's | Just being signed in to the wiki |
  | **Whoever controls the server** | Has no way to open it | Could, with the master key |
  | **If the password is forgotten** | **It is lost forever**: nobody can recover it, only delete the document | Does not apply |

- **They are shared only if the author wants to**, person by person; each one opens them with their personal vault. They carry a watermark.
- **They belong to the person, not to the area.** Changing areas does not take them away from anyone. If someone leaves the wiki, each sealed document they shared passes to the first person with access who can edit it (or read it, if nobody can edit), and the others can still open it; the ones they did not share are deleted. [More detail](manual/FAQ.md#qué-pasa-con-mis-sellados-si-me-voy-de-la-empresa) (in Spanish).

**How to do it:** in the area menu, *Sealed → Seal a document*. Or, while writing a new page, the *Seal a document* button in the editor: the address goes from `area/path` to `area / Sealed / path`. You write in the same editor as pages, with live preview, and *Seal* opens a dialog asking for the path and how it opens. Images added in *Sealed → Seal a document* are stored encrypted. Images pasted into a new page before sealing it are already in the area, unencrypted: the dialog warns you.

### Identity

- Local accounts, LDAP and Active Directory (AD, Samba AD, OpenLDAP, FreeIPA, 389 DS) with sync and automatic offboarding. An account created by hand that later signs in through the directory becomes a directory account with all its content; the superadmin keeps their local password and can use both.
- Second factor with TOTP or passkeys, visible sessions and password recovery by email.
- Terms of use that each person accepts on sign-in, with a record of who and when.

### Administration

- Audit log with a hash chain, copy to syslog and an evidence package for auditors.
- Daily backups with retention, encrypted copy to S3 and a restore that tests itself every week. Back up, download, upload, restore and delete from the panel.
- Content health, `doctor --security`, metrics for Prometheus.
- Imports Wiki.js 2.x and Markdown folders; exports a whole area.
- Company branding, light, dark and pink modes, interface in Spanish and English, and accessible reading fonts.

## What is encrypted

| What | Encrypted | Who can open it |
| :--- | :---: | :--- |
| Sealed **with a password**: text, history and files | ✅ | Whoever knows the password and the people its author gave access to |
| Sealed that opens **with the session** | ✅ | Its author and the people they gave access to; also whoever controls the server and has `master.key` |
| Secrets: second factor, SMTP and LDAP passwords, queued emails | ✅ | The wiki, with `master.key` |
| Backup copy outside the server (S3) | ✅ | Whoever has `backup.key` |
| Account passwords | Hash only | Nobody: they are not stored (Argon2id) |
| **Regular pages** and their files | ❌ | Inside the wiki, the isolation between areas protects them; whoever copies the server's disk can read them |
| **Local** and downloaded **backups** | ❌ | They carry the pages in the clear; sealed documents and secrets stay encrypted inside |

- **Two keys, neither one in the database or in the backups:** `master.key` (the wiki) and `backup.key` (external copies). Keep a copy of each outside the server.
- **To protect regular pages too**, encrypt the server's disk.
- It uses XChaCha20-Poly1305, Argon2id and X25519, from Go's official library. Details in [SECURITY.md](.github/SECURITY.md#qué-se-cifra) (in Spanish).

## Configuration

**From the panel**, under *Administration*, with no restart:

| **Appearance**: name, colors, logo and terms of use | **Directory**: LDAP or Active Directory |
| :---: | :---: |
| <img src=".github/capturas/apariencia.png" alt="Administration, Appearance: site title, company, sign-in message and terms of use"> | <img src=".github/capturas/directorio.png" alt="Administration, Directory: directory type, servers and StartTLS"> |

| **Backups**: time, how many to keep and S3 target | **Audit log**: who did what and when |
| :---: | :---: |
| <img src=".github/capturas/respaldos.png" alt="Administration, Backups: daily backup time, how many to keep and external target"> | <img src=".github/capturas/auditoria.png" alt="Administration, Audit log: list of actions with date, person and filters"> |

Email (SMTP), templates, people and areas are also configured there.

**On the server**, in the `.env` file next to `compose.yaml`. Apply it with `docker compose up -d`:

| Variable | What for | If omitted |
| :--- | :--- | :--- |
| `KUDAWIKI_BASE_URL` | The address people use. Outside `localhost` it must be `https://` | `http://localhost:8080` |
| `KUDAWIKI_PORT` | The server port | `8080` |
| `KUDAWIKI_TRUST_PROXY` | `true` if there is a reverse proxy in front | `false` |
| `KUDAWIKI_BIND` | `0.0.0.0` opens it to the network, only with the wiki's own TLS | `127.0.0.1` |
| `KUDAWIKI_TLS_CERT_FILE`, `KUDAWIKI_TLS_KEY_FILE` | Certificate and key, to use TLS without a proxy | No TLS of its own |
| `KUDAWIKI_VERSION` | `1` follows the latest 1.x; `1.0.0` pins it | `1` |
| `KUDAWIKI_METRICS_ALLOW_CIDRS` | Networks allowed to read `/metrics` | Nobody |
| `KUDAWIKI_TIME_NTP_SERVER` | NTP server that *Health* compares the clock against | Not compared |

What is set on the server overrides the panel, which shows it locked.

## Install

You need Docker with Compose v2. On Linux:

```sh
mkdir kudawiki && cd kudawiki
curl -fsSLO https://github.com/athomo001/kudawiki/releases/latest/download/compose.yaml
curl -fsSL https://github.com/athomo001/kudawiki/releases/latest/download/env.example -o .env
chmod 600 .env                 # set the URL, and the email and name of the first superadmin
docker compose pull
docker compose run --rm init   # asks for the superadmin password
docker compose up -d
```

Always run the `docker compose` commands in the folder that holds `compose.yaml` (here, the one you just created; in a clone of the repository, `deploy/`). It runs at <http://localhost:8080>. After that, without fail:

1. **Take the master key off the server** (`docker cp kudawiki:/keys/master.key .`) and keep it
   somewhere else. Without it, sealed documents that have no password cannot be opened and the wiki cannot be moved to another server.
2. Sign in, enable the second factor in *My profile* and check *Administration → Health*.
3. To use it over a network, publish it with TLS behind a proxy.

All of that, plus Windows, a port already in use, installing from source, updating and going back, is in **[INSTALAR.md](manual/INSTALAR.md)** (in Spanish).

## Daily use

Almost everything is done from [*Administration*](#configuration). The console is for what cannot be done from the web:

```sh
docker compose exec kudawiki /kudawiki admin unlock ana@acme.com         # nobody can sign in
docker compose exec kudawiki /kudawiki admin set-password ana@acme.com   # change a password
docker compose exec kudawiki /kudawiki doctor --security                 # check the installation
docker compose exec kudawiki /kudawiki                                   # list every command
```

**Do not delete the volumes** `kudawiki_data` and `kudawiki_keys` (`down -v`, or *Volumes* in Docker Desktop): they hold the database, the local backups and the master key. If the wiki does not start, [`INSTALAR.md`](manual/INSTALAR.md#si-la-wiki-no-arranca) explains each message.

**Update** (in the `compose.yaml` folder; the wiki backs up the database before migrating):

```sh
docker compose pull && docker compose up -d
```

## Documentation

These documents are in Spanish.

| For | Where |
| :--- | :--- |
| Common questions: sealed documents, people leaving, keys, backups, the wiki does not start | [FAQ](manual/FAQ.md) |
| Install, publish with TLS, update, back up, move the wiki to another server | [INSTALAR.md](manual/INSTALAR.md) |
| What is encrypted and how, report a vulnerability, verify downloads | [SECURITY.md](.github/SECURITY.md) |
| What each version brings | [CHANGELOG.md](manual/CHANGELOG.md) and [Releases](https://github.com/athomo001/kudawiki/releases) |
| What comes next | [FASES.md](manual/FASES.md) |
| Develop: stack, commands, commits and versions | [CONTRIBUTING.md](.github/CONTRIBUTING.md) |

## The name

*Kudawiki* joins *kuda* + *wiki*. *Kuda* (also written *kudaü* or *küdaw*) means "work" or "task" in Mapudungun, the Mapuche language. *Küdawn* (to work) and *küdawfe* (worker) come from the same root.

The logo is three stacked layers, one per area: each area has its own space, separate from the others.

## License

Copyright (c) 2026 athomo001. Kudawiki is distributed under the [GNU Affero General Public License v3.0](LICENSE) (AGPL-3.0): you may use, study, modify and redistribute it, and anyone who offers a modified version to other people over a network must give them its source code.

Each version ships `LICENSE` and `THIRD_PARTY_NOTICES.txt`, with the copyright and license of the third-party libraries it contains: as release files and in `/licenses/` inside the image.
