# Fases de Kudawiki

Cómo vamos y qué viene. El detalle de cada función está en [spec/SPEC.md](spec/SPEC.md); el mapa del producto en [spec/MAPA.md](spec/MAPA.md) y lo hecho en [CHANGELOG.md](CHANGELOG.md).

**Leyenda:** ✅ hecho · 🟡 en curso · ⚪ pendiente

| Fase | Nombre | Entregable | Estado |
| :--- | :--- | :--- | :---: |
| [F0](#f0--diseño-y-especificación) | Diseño y especificación | SPEC cerrado, mockups, logo | 🟡 |
| [F1](#f1--esqueleto-m0) | Esqueleto (M0) | Binario que arranca y permite iniciar sesión | 🟡 |
| [F2](#f2--wiki-con-aislamiento-m1) | Wiki con aislamiento (M1) | Wiki usable por áreas + tests de contención | ✅ |
| [F3](#f3--niveles-auditoría-y-respaldos-m2) | Niveles, auditoría y respaldos (M2) | Lo necesario para usarla con datos reales | ✅ |
| [F4](#f4--propuestas-y-notificaciones-m3) | Propuestas y notificaciones (M3) | Modo draft completo | ✅ |
| [F5](#f5--espacio-personal-y-vigencia-m4) | Espacio personal y vigencia (M4) | Borradores privados, plantillas, revisión periódica, acuse de lectura y cuestionarios | ✅ |
| [F6](#f6--identidad-ad-y-2fa-m5) | Identidad, AD y 2FA (M5) | Login con Active Directory, TOTP, passkeys, bajas, artículos compartidos entre áreas | ✅ |
| [F7](#f7--documentos-sellados-m6) | Documentos sellados (M6) | Cifrado de sobre, bóveda, llave maestra | ✅ |
| [F8](#f8--endurecimiento-y-v10-m7) | Endurecimiento y v1.0 (M7) | **v1.0** lista para producción | ✅ (la etiqueta sale sola con el próximo push) |
| [F8-B](#f8-b-faltantes) | Faltantes antes de v1.0 | Respaldos y borrar todo en el panel, modos de color, Mi perfil, borrar y descargar respaldos | ✅ |
| [F9](#f9-hardening) | Hardening | SOC 2, ISO 27701, ISO 27001 | ⚪ |
| [F9-B](#f9-b--sso-oidc-y-saml-20) | SSO: OIDC y SAML 2.0 | Entrar con Entra ID, Google, Okta, Keycloak o ADFS, con grupos a áreas como el directorio | ⚪ |
| [F10](#f10--post-implementacion) | Después de v1.0 | Comentarios, PDF, MCP… | ⚪ |

Cada fase termina cuando se cumple su **criterio de salida**, no cuando se acaba la lista. Lo que no alcance pasa a la fase siguiente y se anota en el CHANGELOG.

---

## F0 — Diseño y especificación

**Objetivo:** que el SPEC esté lo bastante cerrado para empezar a programar sin rehacer el modelo de datos.

**Hecho**
- [x] Pre-spec y primera versión del SPEC con las decisiones base (áreas, niveles, propuestas, sellados, espacio personal).
- [x] Investigación de Wiki.js 2.x (estable), `vega` y `scarlett` (3.x experimental); comparativa en SPEC §20.
- [x] Ampliaciones del SPEC: etiquetas, enlaces, vigencia, plantillas, Markdown extendido, autoguardado, notificaciones, auditoría endurecida, salud del contenido, importador Wiki.js.
- [x] Baja de usuarios, ciclo de vida de áreas, traslados, acuse de lectura, marca de agua, llave maestra, recuperación por consola, datos personales.
- [x] Buscador rediseñado (pesos, raíces de palabras, tipeos, filtros).
- [x] Interfaz en español e inglés y preferencias de lectura (OpenDyslexic, Atkinson, espaciado).
- [x] Mockups: Lector, Editor, Propuestas, Sellado — aprobados el 2026-10-26 en el diseño ["Kudawiki — Interfaz"](https://claude.ai/artifact/VdzikVaZkB7LTc3ffJSTmu) (SPEC §15, identidad visual). Aplicarlos a la interfaz real es F3.4.
- [x] Logo (D · Capas), favicon y origen del nombre.
- [x] Mapeo contra ISO 27001 (SPEC §21).
- [x] Marca de la empresa configurable (SPEC §15.1), recuperación de contraseña por correo (§8.5) e integración LDAP completa (§8.6) — spec v0.6.
- [x] Acuse de lectura pedido también por editores, con aperturas (§4.14), y cuestionarios con puntaje, historial e intentos configurables (§4.16) — spec v0.7 (sin publicar).

**Pendiente**
- [ ] Resolver las decisiones abiertas de SPEC §19 (las que bloquean el modelo de datos primero: 5, 10, 11, 15).
- [ ] Sección "Stack" en el SPEC con versiones. Ya decididos: driver SQLite (`modernc.org/sqlite`, §19.33), i18n propia (§19.34) y Milkdown para el editor visual (§4.2, 2026-10-28; se construye en F8).
- [x] Licencia del proyecto: AGPL-3.0 desde el 2026-12-14 (`LICENSE`, SPEC §19.31, ADR-0015); antes era privada.
- [x] `SECURITY.md`.
- [x] Infraestructura del repo: `go.mod` (toolchain fijado), estructura de §16, `Makefile` y CI (`.github/workflows/ci.yml`: gofmt, vet, staticcheck, tests con `-race`, govulncheck, `pnpm audit`, build de la imagen). Falta verlo verde en GitHub.
- [ ] Mockups que faltan: cuestionario (crear, responder, resultados), inicio personal, "quién puede ver esto", panel de superadmin (incluidas Apariencia y LDAP), recuperar contraseña, vista móvil. *(El modo oscuro se construyó sin mockup el 2026-11-03, B4: el dueño rechazó el mockup y pidió un ícono.)*

**Criterio de salida:** SPEC v1.0 congelado (los cambios posteriores pasan por el CHANGELOG), repo con CI verde sobre un `main.go` vacío.

---

## F1 — Esqueleto (M0)

**Objetivo:** el binario existe, arranca, crea su base de datos y deja entrar al primer superadmin.

- [x] Configuración (`kudawiki.yaml` + variables `KUDAWIKI_*`), solo con las claves que usa F1.
- [x] SQLite en WAL, pool de lectura + una conexión de escritura, migraciones embebidas (tablas `users` y `sessions`).
- [x] `kudawiki init`: BD, MASTER_KEY y primer superadmin; no se puede correr dos veces.
- [x] Chequeos de arranque idempotentes: MASTER_KEY presente y de 32 bytes, migraciones aplicadas. Los secretos por instalación (§13.6) llegan con la función que los usa.
- [x] Login local (Argon2id, política con lista de contraseñas comunes), sesiones (12 h / 7 días), CSRF, rate limit (10 / 15 min por IP+email).
- [x] Pipeline de middleware y cabeceras de seguridad (§14.5): RequestID + log + recovery, CSP estricta, CSRF, sesión.
- [x] Frontend Svelte (login e inicio) embebido con `go:embed`, i18n ES/EN montado desde el inicio. Node 26 LTS (`ui/.node-version`) y pnpm (`ui/pnpm-lock.yaml`, versión fijada en `packageManager`).
- [x] `/healthz`, `/readyz`, logs JSON.
- [x] Imagen Docker de un solo contenedor (`Dockerfile`, `deploy/compose.yaml`) y `kudawiki healthcheck` (§13.11).

**Criterio de salida:** `docker compose run --rm init` y `docker compose up` levantan la wiki en un solo contenedor (y el binario suelto también arranca en Linux); se inicia sesión y se cierra sesión desde el navegador.

**Pendiente para cerrar F1:** ver el CI verde en GitHub (falta el primer push). Probado en el navegador el 2026-10-27: init, login y logout en el contenedor.

---

## F2 — Wiki con aislamiento (M1)

**Objetivo:** una wiki usable por áreas, con el aislamiento probado desde el día uno.

- [x] Áreas, miembros y roles; capa `repo` que exige `Scope{WsID, MaxRank}`; frontera de área y RoleGuard con 404 uniforme; panel de superadmin (personas y áreas) y miembros para el admin de área. *(F2.1)*
- [x] Alta de usuarios por invitación con enlace manual, de un solo uso y válido 7 días (§8.5.3). *Adelantado desde F4: sin usuarios no se puede probar el aislamiento; el envío por correo sigue en F4.* *(F2.1)*
- [x] Páginas, árbol, render en servidor (goldmark + bluemonday + chroma), con bloqueo optimista y fuzzing del render. *(F2.2)*
- [x] Extensiones de Markdown (§4.10): avisos, pestañas, pasos, desplegables, `[[toc]]`, `[[children]]`, teclas, fórmulas (KaTeX como MathML) y Mermaid en un iframe aislado. *(F2.3)*
- [x] Mover y renombrar páginas con su subárbol, alias que redirigen y reescritura de los enlaces en todo el área (§4.1, §4.7). *(F2.4)*
- [x] Historial, diff por líneas, revertir. *(F2.2; falta el resaltado dentro de la línea, §4.3)*
- [x] Media: subida con detección de tipo, miniaturas en Go puro, pegar y arrastrar en el editor, servida con CSP `sandbox`; hereda el nivel de su página. *(F2.3; la papelera de huérfanas llegó con F3.2)*
- [x] Etiquetas con conteos filtrados por nivel, enlaces internos `[[ruta]]` con enlaces rotos marcados y "qué enlaza aquí". *(F2.4)*
- [x] Búsqueda §9: FTS5 con los pesos de §9.1, raíces en español e inglés, tildes, prefijos, frases, exclusiones, OR, filtros `tag:`/`path:`/`autor:`/`desde:`, "¿quisiste decir?" por trigramas, búsquedas sin resultados para el admin, índice reconstruible (`kudawiki search rebuild` y al arrancar). Fuzzing de la consulta contra FTS5 real. *(F2.5)* Pendiente: la sección del encabezado en Ctrl+K, los filtros con conteos en la página de resultados y la prueba de carga (p95 < 50 ms con 50 000 páginas, §9.5) en F2.6.
- [x] Interfaz: lector con índice, editor Markdown (CodeMirror 6 con vista previa del servidor, se carga solo al editar), árbol e historial con diff. *(F2.2)*
- [x] Interfaz de búsqueda: Ctrl/Cmd+K con resultados en vivo y visitadas hace poco, página de resultados paginada. *(F2.5)*
- [x] **Matriz de tests de contención** (§17): seis personas × los 22 endpoints del área × cuatro niveles (N1, N2, N3, inexistente), con 404 idéntico byte a byte donde no corresponde; barrido de fugas con marcas únicas en título, encabezados, contenido y etiquetas de cada página, con control positivo; y un test que falla si una ruta del router no está en la matriz. Verificada con mutaciones (quitar el filtro de nivel del árbol o de los backlinks la hace fallar). *(F2.6)*

**Criterio de salida:** dos áreas con contenido sembrado; ningún test de contención encuentra una fuga (rutas, búsqueda, media, etiquetas, backlinks).

**Cumplido el 2026-10-27** (`TestContainmentMatrix`, `TestEveryRouteIsInTheMatrix`). La búsqueda cumple además el objetivo de §9.5 con 50 000 páginas (p95 44 ms; medida de nuevo el 2026-10-29 de punta a punta por la API: p95 41 ms, ver SPEC §9.5). Pendientes de §9 que no bloqueaban la salida: la sección del encabezado en Ctrl+K y los filtros con conteos en la página de resultados (hechos en F3.4c).

---

## F3 — Niveles, auditoría y respaldos (M2)

**Objetivo:** lo mínimo para poner datos reales.

- [x] Niveles de lectura N1–N3: elegirlos en el editor (hasta el propio), herencia hacia abajo con revisión `level_changed`, páginas nuevas con el nivel de su padre, insignia 🔒 en el árbol y el lector. *(F3.1)*
- [x] Fugas por niveles resueltas (§19.35, §19.36): una sola respuesta para toda ruta no disponible, y al mover las páginas ocultas se quedan en su lugar. *(F3.1; registrado en la auditoría desde F3.3)*
- [x] "¿Quién puede ver esto?" (§3.4) con simulador de nivel, calculado con la misma regla que autoriza (`repo.CanRead`). *(F3.1)*
- [x] Papelera y purga (§4.5): borrar manda el subárbol visible a la papelera como una unidad (las ocultas se quedan, §19.37), restaura el admin o quien borró (§19.38), la ruta queda libre, y un job diario purga lo vencido con sus revisiones y archivos, manda a la papelera la media huérfana de más de 7 días y borra las `search_misses` de más de 90 (§9.6). *(F3.2; registrado en la auditoría desde F3.3)*
- [x] Auditoría con cadena de hashes (§11): lista cerrada de acciones que no compila fuera de la lista, registro después del éxito desde los servicios, eventos del sistema sin actor, meta sin contenido, copia del actor fuera del hash, logins fallidos sin inundar, piso de 180 días también en la BD, retención en la purga diaria, `kudawiki audit verify`, y vistas del superadmin y del admin de área con el filtro en `repo`. *(F3.3; la copia a syslog y la exportación JSONL/CSV pasan a F8, el modo auditoría a F6)*
- [x] Interfaz con el diseño aprobado (SPEC §15, ["Kudawiki — Interfaz"](https://claude.ai/artifact/VdzikVaZkB7LTc3ffJSTmu)): barra superior oscura, menú lateral azul con el árbol, migas de pan, columna derecha (índice, etiquetas, qué enlaza aquí, metadatos), columna de acciones de íconos, selector ES/EN y preferencias de lectura (`Aa`: OpenDyslexic, Atkinson, espaciado amplio; guardadas por usuario, fuentes embebidas). Se aplica a todas las pantallas que existen, también a las que no tienen mockup propio; lo de fases posteriores no aparece hasta su fase. *(F3.4: a, marco, lector, idioma, preferencias de lectura, fuentes y logo; b, editor, diff en el conflicto y dentro de la línea, ruta editable y divisor; c, resto de pantallas, sección y filtros de la búsqueda, reenviar invitaciones; d, descripción e ícono por página, configuración del área, extras del lector, atajos y favicon. El modo oscuro con conmutador espera su mockup, B4)*
- [x] Backups automáticos, backup previo a migraciones, `restore`. También `migrate --dry-run`, no arrancar contra un esquema más nuevo y el rate limit en toda la API. *(F3.5; el destino externo y el cifrado del respaldo son de F8)*
- [x] Salud del contenido (`kudawiki doctor` y la pantalla Salud): enlaces, árbol, media y búsqueda. *(Vigencia, sellados y propuestas se suman en F5, F7 y F4)*
- [x] Recuperación por consola (§13.6): `kudawiki admin unlock`, `set-password`, `create-superadmin` y `revoke-sessions`, auditados como evento del sistema `cli`. *(F3.6; `reset-2fa` llega con el 2FA en F6 y el aviso a los superadmins con las notificaciones en F4)*
- [x] Marca de la empresa: título, colores con contraste automático, logo y favicon con sus variantes, sin parpadeo (§15.1). Pantalla **Administración → Apariencia** con vista previa en vivo, paletas sugeridas y "Restablecer a Kudawiki"; lo que fija el archivo de configuración gana y se ve bloqueado. *(F3.6; las variantes para el correo y la marca de agua llegan con F4 y F7, la vista oscura del panel con el modo oscuro (B4), y Apariencia, sin mockup propio, usa el marco y los formularios del diseño aprobado)*
- [x] Ajustes que pidió el dueño al probar F3 (2026-10-29): **Mi perfil** con foto, nombre, áreas, idioma, lectura y **cambio de contraseña** (§8.5.2, adelantado de F4); al entrar, directo a la wiki y selector de área solo con más de una; lector a todo el ancho, sin el título repetido y con **Escuchar** (voces del equipo); en el editor, **Elegir carpeta** (también en "Mover"), **Guía de Markdown**, `Ctrl+B` / `Ctrl+I` (§15) y **columnas sincronizadas**, con clic en la vista previa para ir a esa línea (§4.2); **avisos de Wiki.js** (`{.is-info}`) y botón **Copiar** en los bloques de código, y tablas que no cortan palabras ni código por la mitad (§4.10); **inicio del área** con portada, anuncios, actividad y más vistas (§4.17). *(F3.7; el inicio del área no tiene mockup propio y usa el marco y los formularios del diseño aprobado; el aviso por correo del cambio de contraseña llega con F4)*

**Criterio de salida:** restaurar un backup en otra máquina y que `audit verify` pase; los tests de contención cubren los tres niveles; todas las pantallas siguen el diseño aprobado.

**Cumplido el 2026-10-29.** Un respaldo restaurado en otra carpeta pasa `audit verify` (F3.5, `TestRestoredBackupPassesAuditVerify`), la matriz de contención cubre N1, N2 y N3 (F3.1) y todas las pantallas siguen el diseño aprobado (F3.4; Apariencia con el mismo marco). Pasaron a otras fases: syslog y exportación de la auditoría, destino externo y cifrado de los respaldos (F8); modo auditoría y `admin reset-2fa` (F6); modo oscuro con conmutador (B4, espera su mockup).

---

## F4 — Propuestas y notificaciones (M3)

- [x] Propuestas: ciclo completo, diff, merge a 3 vías, aprobar con cambios, excepciones por subárbol (§5), y lectores que proponen si el área lo permite (§19.5). *(F4.3; sus notificaciones, en F4.5)*
- [x] Barra de formato del editor (diseño aprobado, §4.2) y texto oculto `[[secret:…]]` y `:::secret` (§4.10), pedidos por el dueño el 2026-10-30. *(F4.4)*
- [x] Notificaciones in-app y email: outbox, agrupación, ventana de email, baja en un clic (§12.1), con las de propuestas y el recordatorio al aprobador (§5.3). *(F4.5; las demás categorías llegan con su función, y la purga de los avisos leídos, con §13.10 en F8)*
- [x] Seguir páginas, solas o con sus subpáginas, y seguir lo que uno crea o edita. *(F4.5)*
- [x] Correos con la marca de la empresa (logo incrustado) y correo de prueba (§12): **Administración → Correo** con candados, contraseña cifrada con la MASTER_KEY y la respuesta del servidor a la vista. *(F4.1; la cola con reintentos, con F4.2)*
- [x] Recuperación de contraseña, envío de invitaciones por correo y el aviso *"Tu contraseña cambió"* (§8.5), con la cola persistente de correos (§12.1). El alta con enlace manual ya está desde F2 y el cambio de contraseña desde el perfil, desde F3.7. *(F4.2)*
- [x] El superadmin cambia el nombre y la descripción de un área desde **Administración → Áreas**, sin ser miembro (§3.1, §14.2), pedido por el dueño el 2026-10-30. *(La dirección `/slug` sigue en F8, B17)*
- [x] Tamaño (`=480x`, `=50%`) y posición (centrada, izquierda, derecha) de imagen como en Wiki.js, y dos imágenes lado a lado, sin HTML, con el menú *Imagen: tamaño y posición* en la barra del editor (§4.4), pedido por el dueño el 2026-10-30.
- [x] Autoguardado en servidor y aviso de edición concurrente (§4.11): recuperar o descartar al volver, borradores de páginas nuevas y *"Ana también está editando esta página"*. *(El borrador cifrado de los sellados, con F7)*
- [x] Resumen del cambio obligatorio por área y retención del historial (§4.3, B8).
- [x] Navegador de archivos del área y borrar media (§4.4, B10).
- [x] Autocompletado de `[[enlaces]]` en el editor (§15, B6). *(Las plantillas, con F5)*
- [x] Salud del contenido: propuestas que pasaron el plazo de revisión y las que hay que rehacer (§13.7). *(Estaba en `docs/trazabilidad.md` como parte de F4 y faltaba en esta lista)*

**Criterio de salida:** un área en modo `required` funciona de punta a punta con dos personas reales; un usuario local recupera su contraseña por correo.

✅ Cumplido el 2026-10-30 con el binario final: propuestas en modo `required` con dos personas a la vez (Chrome 41/41) y recuperación de contraseña por correo (Chrome 17/17).

---

## F5 — Espacio personal y vigencia (M4)

Orden acordado con el dueño el 2026-10-30: 1. plantillas → 2. vigencia → 3. espacio personal → 4. acuse de lectura → 5. cuestionarios.

- [x] Espacio personal y publicación a un área (directo o como propuesta). *(F5.3, con el modo auditoría del superadmin y el inicio personal `/me`, B5)*
- [x] Plantillas por área y globales (§4.9). *(F5.1; el intervalo de revisión por defecto llega con la vigencia)*
- [x] Vigencia del contenido: dueño, intervalo de revisión, verificación, cola de revisión. *(F5.2, con avisos, búsqueda `estado:vencida` y salud)*
- [x] Acuse de lectura (§4.14): solicitudes de admins y de editores a lectores, aperturas, recordatorios, panel y CSV. *Adelantado desde F8.* *(F5.4)*
- [x] Cuestionarios (§4.16): editor de preguntas, versiones, intentos con orden revuelto y tiempo límite en servidor, historial, resultados por persona y por pregunta, intentos extra. *(F5.5; el traspaso en la baja va con F6 y la retención y el traslado entre áreas con F8)*

**Criterio de salida:** un borrador personal llega a un área con su historial; una página vencida avisa a su dueño; un editor asigna un procedimiento con cuestionario a los lectores y ve quién lo abrió, quién aprobó y qué pregunta se falla más.

✅ Cumplido el 2026-10-30 con el binario final: el borrador personal publicado en un área con su historial y su media (Chrome 30/30); la página vencida con su aviso y *Marcar como vigente* (Chrome 26/26; el aviso del worker en `TestReviewNotices`); el editor asigna el procedimiento con cuestionario a dos lectores y ve que Lucía la abrió y aprobó, que Pedro reprobó sin intentos y que la pregunta más fallada es la primera, con la alternativa equivocada (Chrome 28/28; acuse 22/22). `go test -race ./...` sin carreras.

---

## F6 — Identidad, AD y 2FA (M5)

Orden del 2026-10-31: 1. TOTP (F6.1a) → 2. reauth (F6.1b) → 3. mis sesiones, aviso de login nuevo y B16 (F6.1c) → 4. passkeys (F6.1d) → 5. baja de usuarios con B14 y B15 → 6. LDAP/AD, en tres partes: conexión y diagnóstico (F6.2a) → login, JIT, mapeo de grupos y vinculación (F6.2b) → sincronización periódica, salvaguardas y bajas desde AD (F6.2c).

- [x] TOTP (§8.1). *(F6.1a, 2026-10-31: obligatorio para los admins —opcional para todos desde el 2026-11-02, salvo `auth.totp.enforce_for`—, segundo paso del login, códigos de recuperación, restablecer desde el panel y `kudawiki admin reset-2fa`; Chrome 30/30)*
- [x] Reautenticación (§8.2). *(F6.1b, 2026-10-31: contraseña + código por 10 minutos y por sesión, exigida al cambiar miembros y en el modo auditoría; Chrome 22/22)*
- [x] Mis sesiones, aviso de inicio de sesión nuevo y el superadmin cerrando las sesiones de otra persona (§8.2, B16). *(F6.1c, 2026-10-31: listar y cerrar, *cerrar todas las demás*, correo `new_login`; Chrome 20/20)*
- [x] Passkeys (§8.1): segundo factor equivalente al TOTP y login sin contraseña para usuarios locales; la reauth las acepta. *(F6.1d, 2026-10-31: registro con reautenticación, *Entrar con una passkey*, segundo paso, reauth, cumplen el 2FA obligatorio, restablecer las borra; Chrome 17/17)*
- [x] Baja de usuarios (§8.4) con período de gracia, con la seudonimización en la auditoría (B14) y activar o desactivar personas y dar o quitar superadmin desde el panel (B15). *(F6, 2026-11-01: 30 días de gracia, receptor por área, último admin, transferencia de páginas, cuestionarios y solicitudes de lectura, borrado de lo no publicado, aviso al receptor, quitar de un área transfiere, seudónimo al año, reactivar y superadmin con reauth; Chrome 29/29. Los sellados, con F7; la baja detectada en AD, con LDAP)*
- [x] LDAP: configuración desde el panel y el archivo, pruebas de conexión y de usuario, cualquier directorio (`ad`, `openldap`, `generic` con detección automática) (§8.6.1, §8.6.4, §8.6.5). *(F6.2a, 2026-11-01: `internal/ldap`, contraseña de la cuenta de servicio cifrada y que no viaja a otro servidor, cifrado obligatorio, guardar exige que la prueba pase o *Guardar igual* auditado, failover, servidor LDAP en memoria para las pruebas; Chrome 29/29)*
- [x] LDAP: login, JIT, mapeo de grupos, solo grupos mapeados, vinculación de cuentas locales, reauth con el bind (§8.3.1–8.3.3, §8.6.2, §8.6.3). *(F6.2b, en tres partes. F6.2b-1 ✅ 2026-11-01: migración 0033, reglas de mapeo con vista previa obligatoria y reauth, grupos anidados en AD y fuera de AD, `group_member_filter`, *Probar un usuario* con grupos y áreas; Chrome 26/26. F6.2b-2 ✅ 2026-11-01: login con el directorio después de la cuenta local, JIT por identidad, membresías por grupo al entrar, solo grupos mapeados, códigos 532/773 de AD, reauth y apagar el 2FA con el bind, perfil de solo lectura; Chrome 19/19. F6.2b-3 ✅ 2026-11-02: vincular una cuenta local (con reauth, exige un grupo con regla, nunca el último superadmin local), foto del directorio, `password_help_url` en el login y el perfil, *Gestionado por AD* en miembros.)*
- [x] LDAP: sincronización periódica, salvaguardas, bajas desde AD hacia §8.4, `kudawiki ldap sync`, desanclar, estado en `/readyz` y log de depuración (§8.3.3–8.3.6, §8.6.5). *(F6.2c ✅ 2026-11-02: plan completo antes de aplicar, altas de antemano, bajas con la gracia de §8.4, `removal_ratio`/`empty_group`/`truncated` con aviso a los superadmins y forzar desde el panel, *Ver qué haría* y *Sincronizar ahora*, desanclar, estado y log de 30 min, el porqué en *¿Quién puede ver esto?*; Chrome 38/38)*
- [x] Avisos de la cuenta que quedaban para F6 (§12.1, §8.5.1): `role_changed` (categoría `account`, no desactivable, migración 0034), `two_factor_changed` y `password_reset_ldap`. *(F6.2c ✅ 2026-11-02; Chrome 17/17)*
- [x] Ajustes que pidió el dueño al cerrar F6 (2026-11-02): la verificación en dos pasos pasa a ser opcional (`auth.totp.enforce_for: none` por defecto, §8.1) ✅, los archivos que nadie usa se borran pasado un día, también los que se sacaron de una página (§4.4) ✅, y la **administración ordenada** según el diseño aprobado ["Kudawiki — Administración"](https://claude.ai/artifact/16cGXRKssEWgDCmKnEGFVz) (SPEC §15): zona propia con menú agrupado, cabecera fija, ajustes en dos columnas, barra de guardado, Directorio en pestañas, Personas y Áreas como tablas, y *Administrar área* para el admin de área. *(F6.3)*
- [x] **Una propuesta abierta por persona y página** (§5.2, decisión del dueño del 2026-11-02): los envíos repetidos de una persona sobre una página se suman a su propuesta abierta (pendiente o rechazada) en vez de crear otra; si estaba rechazada, enviar la reenvía; al abrir *Editar* en esa página, el editor sigue desde la propuesta. También al volver a mandar desde el espacio personal. Con tests (`TestProposalAccumulates`, `TestPersonalSpace`) y probado en el navegador.
- [x] **Artículos compartidos entre áreas** (§4.19, ADR-0010; el dueño lo pasó de F9 a F6 el 2026-11-02): un editor pide compartir una página N1 con otras áreas, la aprueba el admin del área de origen y aparece en *Compartido* de cada destino, como vínculo de solo lectura a la versión vigente; mientras está compartida, todo cambio va por propuesta; el destino la puede quitar. *(✅ 2026-11-02, con §19.40 resuelta: migración 0035, `internal/shares`, vía del destino en `repo` sin relajar el `Scope`, enlaces como texto e imágenes por el vínculo, búsqueda y *¿Quién puede ver esto?*, avisos y auditoría en las dos áreas, diez rutas en la matriz de contención; `TestShares`; Chrome 28/28. El traslado entre áreas (F8) y archivar un área también tendrán que terminar los vínculos)*

**Criterio de salida:** probado contra un AD real o Samba AD DC, OpenLDAP, FreeIPA y 389 DS en contenedores, incluida una baja en AD que transfiere el contenido; la conexión se configura y se diagnostica desde el panel. ✅ **Cumplido el 2026-11-02**: `test/ldap/run.sh` (`-tags ldap_integration`) pasa contra Samba AD DC, OpenLDAP con y sin `memberOf`, 389 DS y FreeIPA, con la baja desde el directorio que transfiere la página al admin del área; la configuración y el diagnóstico desde el panel, en Chrome.

---

## F7 — Documentos sellados (M6)

- [x] Cifrado de sobre (DEK por documento), bóveda por usuario, grants. *(F7.1 y F7.2)*
- [x] Acceso de admins con MASTER_KEY, auditado y avisado al autor. *(F7.1)*
- [x] Desclasificar, restablecer contraseña, borrado definitivo. *(F7.1: borrado definitivo; F7.3: desclasificar, restablecer y la lista de sellados del superadmin)*
- [x] Rotación de MASTER_KEY y custodia Shamir. *(F7.4: `kudawiki masterkey rotate`, `split`, `combine`; los custodios siguen abiertos en §19.16)*
- [x] Marca de agua en N3 y sellados. *(F7.5: también en N2 si el área la enciende, §4.15)*
- [x] Archivos de los sellados, cifrados con su DEK (§6.1: "sus revisiones y media también se cifran"). *(F7.6: `sealed_media`, `<id>.enc`, adjuntar en el editor, desclasificar los pasa al área, doctor)*

**Criterio de salida:** con solo `wiki.db` + backups (sin MASTER_KEY) no se recupera texto de ningún sellado (test de grep sobre los archivos). ✅ **Cumplido el 2026-11-02**: `TestSealedNothingInClear` busca el título, el contenido de cada revisión, los archivos y sus nombres de un sellado vivo y de uno borrado en `wiki.db`, su WAL, `storage/` y un respaldo descomprimido, y no aparecen; el texto de una página y un archivo normales sí, como control.

---

## F8 — Endurecimiento y v1.0 (M7)

- [x] Brechas ISO 27001 (§21.2): TLS obligatorio, backups externos + verificación semanal, revisión de accesos, paquete de evidencia, guía de endurecimiento, SBOM. *(F8.1–F8.4, F8.11, F8.12 y F8.14; el aviso de versión en el panel pasó a F9, hoy F10)*
- [x] Auditoría: copia a syslog/journald (`audit.forward`) y exportación JSONL/CSV (§11). *(pasaron de F3.3; F8.2)*
- [x] Editor visual (WYSIWYG → Markdown). *(F8.10: Milkdown, conmutador por persona, ida y vuelta probada)*
- [x] Ciclo de vida de áreas y traslado entre áreas (el acuse de lectura pasó a F5). *(F8.5 y F8.6)*
- [x] Exportar/importar área, importador Wiki.js 2.x, export de datos personales. *(F8.7, F8.8 y F8.9)*
- [x] Pulido de UX, accesibilidad, documentación de operación. *(F8.11: arrastrar y ordenar en el árbol (B7); F8.13: E2E de los flujos; F8.15: E2E de accesibilidad en 18 pantallas y la casilla de tarea con nombre; F8.14: `docs/operacion/` y `deploy/kudawiki.service`)*
- [x] **Auditoría interna y pentest hecho por Claude** (§21.2.2, decisión del dueño del 2026-11-02: reemplazan al pentest externo para v1.0). *(F8.15, 2026-11-03: `docs/seguridad/auditoria-v1.0.md`, 66 chequeos de caja negra; sin críticos ni altos; tres medios y tres bajos, corregidos salvo el residual M-1r, que pasó a F9, hoy F10)*
- [x] **Versiones automáticas e instalación desde GitHub** (§13.9, §13.11, pedido del dueño del 2026-11-03). `tag.yml` etiqueta según los prefijos de los commits cuando el CI de `main` pasa (la primera, v1.0.0) y `release.yml` publica el release con notas automáticas y la imagen firmada como `X.Y.Z`, `X.Y`, `X` y `latest`. `compose.yaml` usa esa imagen, el contenedor y los volúmenes se llaman `kudawiki`, y el manual público está en `deploy/README.md`. `kudawiki version` dice qué corre.

**Criterio de salida:** auditoría interna y pentest sin hallazgos altos abiertos, pruebas E2E verdes, documentación de instalación y operación completa → se etiqueta **v1.0**.

**Cumplido el 2026-11-03**, salvo la etiqueta. Sin hallazgos altos ni críticos abiertos (`docs/seguridad/auditoria-v1.0.md`). E2E 26/26 (`make e2e`). La instalación y la operación están en `docs/operacion/`. `go test ./...`, `make lint` y `make audit` pasan. La etiqueta `v1.0` y el commit esperan el visto bueno del dueño.

---
## F8-B Faltantes

Pedidos del dueño para antes de v1.0. Decisiones del 2026-11-03: el superadmin respalda completo y los admins exportan sus áreas; borrar todo es un botón del panel; restaurar es por consola, con la lista en el panel (SPEC §13.3, §13.8, §13.12, ADR-0013).

- [x] crear un sistema de crear backup, completo y backup de  articulos, tambien que pueda el admin  crear un backup de su area y el admin podria crear backuo de las area que quiera o de todas, ya que actualmente no hay menu sobre eso visualmente *(F8-B.1: **Administración → Respaldos** con *Respaldar ahora*, un respaldo completo; el admin de área ya exportaba su área (F8.7) y ahora, con más de una, **Exportar todas mis áreas**, F8-B.3)*
- [x] crear un sistema para tomar bakup y agregarlos al sistema *(F8-B.1: la lista de respaldos en el panel, y en cada uno el comando de `kudawiki restore`, con y sin Docker; importar el ZIP de un área ya estaba, F8.7)*
- [x] crear un sistema para borrar todo y solo quede la cuenta de admin *(F8-B.4: **Borrar todo** en Respaldos, con reautenticación, la frase `BORRAR TODO` y un respaldo previo que se prueba restaurar; si falla, no borra nada)*
- [x] crear algo para poder configurar backup programado y que se va a respaldar  y donde se enviara o se queda en el mism server  en una carpeta de backup como lo hace wikijs *(F8-B.2: hora, retención y destino S3 desde el panel; siempre completo; la carpeta local solo en `kudawiki.yaml`)*
- [x] Modo oscuro y modo rosa (§15, B4): un ícono en la barra cambia claro → oscuro → rosa con *circular reveal*. *(2026-11-03, adelantado de F9 por el dueño)*
- [x] el panel de usuario es muy tosco hay que mejorarlo *(F8-B.5: **Mi perfil** con el molde de Administración, diseño aprobado el 2026-11-03: ["Kudawiki — Mi perfil"](https://claude.ai/artifact/WFiZsUd4mSKQikbqdtorsY), SPEC §15. Seis secciones en dos grupos, Mi cuenta y Seguridad, con su propia ruta cada una)*
- [x] Borrar respaldos para que no se llene el disco *(F8-B.6, decisión del dueño del 2026-11-03: de los "Antes de actualizar" quedan los 3 últimos, y cada respaldo de la lista tiene *Borrar*, con reautenticación; el último probado y los de antes de borrar todo no se borran. SPEC §13.3)*
- [x] Subir un respaldo desde el panel *(decisión del dueño del 2026-12-14: el sacado a otro lado o la copia cifrada del destino, verificado antes de guardarlo. SPEC §13.3)*
- [x] Restaurar desde el panel *(decisión del dueño del 2026-12-14, reemplaza "restaurar es por consola": revisa el respaldo, reinicia y restaura al arrancar. SPEC §13.3)*
- [x] Descargar un respaldo desde el panel *(F8-B.7, decisión del dueño del 2026-11-03: tal cual, sin cifrar, con reautenticación, sin cache y en la auditoría; la pantalla advierte que trae todo el contenido. SPEC §13.3)*

- [x] Corregir los hallazgos de la revisión de código del 2026-12-14 *(`spec/revision-codigo-2026-12-14.md`: seguridad KW-01 a KW-10, directorio KL-01 a KL-05, calidad KQ-01 a KQ-09, interfaz KU-01 a KU-08 y cumplimiento KC-01, KC-02, KC-04 y KC-05, con las decisiones del dueño del mismo día. Quedan sin cambios, por decisión del dueño, KU-09 y KC-03)*
- [x] Condiciones de uso con aceptación registrada *(§8.8, revisión KC-04, 2026-12-14)*
- [x] Al agregar una persona a un área, sugerir las cuentas que existen en vez de escribir el correo entero *(§3.1, pedido del dueño del 2026-12-14)*
- [x] Área **General** para toda la empresa, que trae la instalación, con el superadmin de admin *(§3.6, pedido del dueño del 2026-12-14)*
- [x] Purgar un área en el momento, sin plazo de gracia *(§3.5, 2026-12-14)*
- [x] Borrar todo, también la configuración, para quedar como recién instalado *(§13.12, 2026-12-14)*
- [x] Agregar personas a un área sin pedir la contraseña cada vez *(§8.2, 2026-12-14)*
- [x] Poder borrar cualquier respaldo, también los de antes de borrar todo *(§13.3, 2026-12-14)*
- [x] Árbol con las carpetas cerradas, como Wiki.js, y migas de pan con enlace a cada carpeta *(§15, pedido del dueño del 2026-12-14)*

**Criterio de salida:** los pedidos de arriba construidos y probados (Go, contención, Chrome), con la documentación al día.

**Cumplido el 2026-11-03.** `go test ./...`, `svelte-check`, E2E 32/32 (con accesibilidad en las pantallas nuevas de Mi perfil y Respaldos) y Chrome (Respaldos 18/18, Mi perfil 18/18, borrar respaldos 9/9, descargar 7/7).

## F9 hardening
- [X] proceso de hardening basandote en soc2 , iso27701, iso 27001 *(análisis de brechas del 2026-11-03 en [docs/seguridad/brechas-f9.md](docs/seguridad/brechas-f9.md): lo hecho, lo que falta y siete pasos propuestos con su criterio de salida, que esperan la aprobación del dueño)*


## F9-B — SSO: OIDC y SAML 2.0

Decisión del dueño del 2026-12-14 (SPEC §8.7, ADR-0014): estaba fuera de v1 (§1.2).

- [ ] Elegir la librería de SAML (§8.7.5) con `supply-chain-risk-auditor` y dejarla en el SPEC.
- [ ] Configuración (`auth.oidc.*`, `auth.saml.*`, archivo y panel, secretos cifrados) y presets de OIDC: Entra ID, Google Workspace, Okta, Keycloak, Auth0, GitLab, Authentik.
- [ ] Login OIDC (PKCE, `state`, `nonce`, JWKS) y SAML iniciado por la wiki (aserción firmada, `InResponseTo`, sin repetición).
- [ ] Alta al primer ingreso, conflicto de correo, vincular cuentas y reglas de grupos a áreas al entrar (§8.7.3).
- [ ] Reautenticación con el proveedor y segundo factor del proveedor (§8.7.4).
- [ ] Panel: *Inicio de sesión único (SSO)* con *Probar* y *Probar el inicio*; botones en el login; ES y EN.
- [ ] Rutas nuevas en la matriz de contención, fuzzing de la respuesta SAML, integración con Keycloak en contenedores.

**Criterio de salida**: con Keycloak en contenedores, una persona entra por OIDC y otra por SAML, reciben sus áreas por grupo, quien no tiene grupo no entra, una aserción repetida o sin firma se rechaza, y la cuenta de emergencia entra con el proveedor caído. Entra ID y Google probados a mano.

## F10  post implementacion

Sin orden fijo; se prioriza según el uso real: regla de dos personas, comentarios, PDF, **gestión documental** (§4.18, pedido del dueño del 2026-11-02: subir PDF, Excel y otros, marcarlos como evidencia o proceso interno, versiones del archivo y verlos en la web; lo abierto en §19.39) junto con la búsqueda en adjuntos, draw.io/Excalidraw, espejo Git de salida, tokens de API + servidor MCP, "¿te sirvió esta página?", chequeo de versiones (`updates.check`, §13.9) con el aviso de seguridad en el panel y en `doctor --security` (§21.2.3, pasó de F8 el 2026-11-03), **render con costo lineal en todo caso** (residual M-1r del pentest de F8.15: reportar a goldmark los párrafos gigantes que siguen siendo cuadráticos y, si no se corrige, un tope por párrafo; `docs/seguridad/auditoria-v1.0.md`), búsquedas sin resultados a la vista de más personas (la actividad y las más vistas se adelantaron a F3.7, §4.17).
