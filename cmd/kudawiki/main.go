// Comando kudawiki: único punto donde se arman las dependencias (SPEC §16.2).
package main

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"flag"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"runtime/debug"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/athomo001/kudawiki"
	"github.com/athomo001/kudawiki/internal/accessreview"
	"github.com/athomo001/kudawiki/internal/areaio"
	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/auth"
	"github.com/athomo001/kudawiki/internal/backup"
	"github.com/athomo001/kudawiki/internal/backups"
	"github.com/athomo001/kudawiki/internal/branding"
	"github.com/athomo001/kudawiki/internal/config"
	"github.com/athomo001/kudawiki/internal/crypto"
	"github.com/athomo001/kudawiki/internal/database"
	"github.com/athomo001/kudawiki/internal/health"
	"github.com/athomo001/kudawiki/internal/httpapi"
	"github.com/athomo001/kudawiki/internal/jobs"
	"github.com/athomo001/kudawiki/internal/mail"
	"github.com/athomo001/kudawiki/internal/masterkey"
	"github.com/athomo001/kudawiki/internal/media"
	"github.com/athomo001/kudawiki/internal/metrics"
	"github.com/athomo001/kudawiki/internal/notify"
	"github.com/athomo001/kudawiki/internal/offboarding"
	"github.com/athomo001/kudawiki/internal/personal"
	"github.com/athomo001/kudawiki/internal/presence"
	"github.com/athomo001/kudawiki/internal/proposals"
	"github.com/athomo001/kudawiki/internal/quiz"
	"github.com/athomo001/kudawiki/internal/reading"
	"github.com/athomo001/kudawiki/internal/repo"
	"github.com/athomo001/kudawiki/internal/sealed"
	"github.com/athomo001/kudawiki/internal/shares"
	"github.com/athomo001/kudawiki/internal/sponsor"
	"github.com/athomo001/kudawiki/internal/transfer"
	"github.com/athomo001/kudawiki/internal/wiki"
	"github.com/athomo001/kudawiki/internal/workspace"
	"golang.org/x/term"
)

// version la graba el build con -ldflags "-X main.version=1.2.3" (Dockerfile, release.yml) a partir
// de la etiqueta del release (§13.9): así quien opera sabe qué corre sin mirar la imagen.
var version = "dev"

const usage = `usage: kudawiki <command> [flags]

commands:
  version      print the version of this binary
  init         create the database, the master key and the first superadmin
               (KUDAWIKI_INIT_EMAIL, KUDAWIKI_INIT_NAME; password is prompted)
  serve        run the web server; outside localhost base_url must be https:// unless
               --insecure-http is given (it warns at every start)
  healthcheck  exit 0 if the local server answers /healthz (Docker HEALTHCHECK)
  search       "search rebuild": regenerate the search index of every page
  audit        "audit verify": check the hash chain of the audit log (exit 1 if broken)
               "audit export --from YYYY-MM-DD --to YYYY-MM-DD [--out file.zip]": evidence package
               for an auditor: the events, the chain check, and a manifest signed with a key
               derived from the master key (exit 1 if the chain is broken)
  migrate      "migrate --dry-run": list the pending migrations without applying them
               (serve applies them, after a backup)
  backup       make a backup now into <data_dir>/backups (the master key is not included)
               "backup verify <file>": test-restore a backup (also .enc) in a temporary folder:
               manifest, SQLite integrity_check and the audit chain; recorded for the panel
               "backup keygen": create the backup key (backup.key_file) that encrypts the
               offsite copy, if the installation is older than it
  restore      "restore <file>": verify a backup and put it in place; the server must be stopped
  masterkey    "masterkey rotate": replace the master key and re-encrypt what it protects, with the
               server stopped and a backup first; if it is cut, run it again. The old key stays
               as <key file>.v<N>: the older backups need it
               "masterkey split --shares N --threshold K": print the key in N shares; any K rebuild it
               "masterkey combine": read shares from stdin, check them against the database and
               write the key file if it is missing
  ldap         "ldap sync [--dry-run]": sync accounts and area memberships with the directory now
               (--dry-run lists what it would do). Exit 1 if a safeguard aborted it
  import       "import wikijs2 --map <mapping.yaml> --as <email> (--dir <folder> | --db <dsn>)":
               bring a Wiki.js 2.x site into the areas of the mapping, from its disk/Git storage
               folder or its PostgreSQL/MySQL database (with history and assets). --dry-run first
               is required: the real run must match the last report
               "import markdown --area <slug> --as <email> <folder | file.zip>": a Markdown folder
               --as is an active superadmin; pages that already exist are never overwritten
  privacy      "privacy export <email> [--out file.zip]": what the wiki holds about a person
               (profile, memberships, sessions, notifications, quiz results, their audit events
               and their personal space); never sealed documents or secrets. Recorded in the audit
  doctor       check the content health (broken links, tree, media, search index);
               --ws <slug> for one area, --fix to rebuild the index and remove stray files
               (with the server stopped). Exit 1 if there are errors
               "doctor --security": check the installation instead: file permissions, where the
               master key lives, TLS, admins without 2FA, a local superadmin for emergencies and
               recent tested backups. Exit 1 if there are errors
  admin        console recovery, for when no superadmin can get in (recorded in the audit log):
                 admin unlock <email>                     lift the lockout after failed logins
                 admin set-password <email>               password is prompted; closes their sessions
                 admin create-superadmin <email> <name>   local emergency account; password is prompted
                 admin revoke-sessions --all | <email>    close the sessions of everyone or of one person`

func main() {
	if len(os.Args) < 2 {
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}
	// Antes de leer la configuración: la versión se consulta también sin instalación.
	if os.Args[1] == "version" {
		fmt.Println(version)
		return
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	fs := flag.NewFlagSet(os.Args[1], flag.ExitOnError)
	configPath := fs.String("config", "", "path to kudawiki.yaml (default "+config.DefaultPath+" if present)")
	dryRun := fs.Bool("dry-run", false, "migrate, ldap sync, import: only list what would be applied")
	wsSlug := fs.String("ws", "", "doctor: only this area")
	fix := fs.Bool("fix", false, "doctor: apply the automatic fixes")
	security := fs.Bool("security", false, "doctor: check the installation hardening instead of the content")
	insecureHTTP := fs.Bool("insecure-http", false, "serve: allow a plain http:// base_url outside localhost")
	from := fs.String("from", "", "audit export: first day (YYYY-MM-DD)")
	to := fs.String("to", "", "audit export: last day (YYYY-MM-DD)")
	out := fs.String("out", "", "audit export, privacy export: file to write")
	positional := parseInterleaved(fs, os.Args[2:])

	cfg, err := config.Load(*configPath)
	if err == nil {
		switch os.Args[1] {
		case "init":
			err = runInit(ctx, cfg, os.Getenv("KUDAWIKI_INIT_EMAIL"), os.Getenv("KUDAWIKI_INIT_NAME"))
		case "serve":
			err = runServe(ctx, cfg, *insecureHTTP)
		case "healthcheck":
			err = runHealthcheck(cfg)
		case "search":
			err = runSearchRebuild(ctx, cfg)
		case "audit":
			err = runAudit(ctx, cfg, positional, *from, *to, *out)
		case "migrate":
			err = runMigrateDryRun(ctx, cfg, *dryRun)
		case "backup":
			err = runBackupCommand(ctx, cfg, positional)
		case "restore":
			err = runRestore(cfg, arg(positional, 0))
		case "masterkey":
			err = runMasterKey(ctx, cfg, positional)
		case "doctor":
			if *security {
				err = runDoctorSecurity(ctx, cfg)
			} else {
				err = runDoctor(ctx, cfg, *wsSlug, *fix)
			}
		case "admin":
			err = runAdmin(ctx, cfg, positional)
		case "ldap":
			err = runLDAPSync(ctx, cfg, positional, *dryRun)
		case "import":
			err = runImport(ctx, cfg, positional, *dryRun)
		case "privacy":
			err = runPrivacy(ctx, cfg, positional, *out)
		case "sponsor":
			err = runSponsor(ctx, cfg, positional)
		default:
			fmt.Fprintln(os.Stderr, usage)
			os.Exit(2)
		}
	}
	if errors.Is(err, errRestart) {
		// Un código distinto de 0: Docker (unless-stopped) y systemd (on-failure) lo levantan de
		// nuevo, y al arrancar restaura el respaldo marcado.
		fmt.Fprintln(os.Stderr, "kudawiki: restarting to restore a backup")
		os.Exit(3)
	}
	if err != nil {
		fmt.Fprintln(os.Stderr, "kudawiki:", err)
		os.Exit(1)
	}
}

// errRestart es el apagado que pide "Restaurar" del panel.
var errRestart = errors.New("restart requested")

// parseInterleaved lee los flags estén antes o después de los subcomandos: el paquete flag
// para en el primer argumento que no es flag, y `kudawiki ldap sync --dry-run` lo dejaría sin leer.
// Los flags que este FlagSet no conoce quedan como argumentos: son de un subcomando, que los lee
// con el suyo (`masterkey split --shares`, `admin revoke-sessions --all`).
func parseInterleaved(fs *flag.FlagSet, args []string) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		name, _, hasValue := strings.Cut(strings.TrimLeft(args[i], "-"), "=")
		f := fs.Lookup(name)
		if !strings.HasPrefix(args[i], "-") || f == nil {
			positional = append(positional, args[i])
			continue
		}
		flags = append(flags, args[i])
		if b, ok := f.Value.(interface{ IsBoolFlag() bool }); !hasValue && !(ok && b.IsBoolFlag()) && i+1 < len(args) {
			i++
			flags = append(flags, args[i])
		}
	}
	_ = fs.Parse(flags) // ExitOnError: un valor inválido ya terminó el proceso
	return positional
}

func arg(args []string, i int) string {
	if i < len(args) {
		return args[i]
	}
	return ""
}

// runInit toma el correo y el nombre del entorno (deploy/.env); la contraseña nunca:
// se pide por consola para que no quede escrita en un archivo.
// Crea la llave primero (O_EXCL: falla si ya existe, así init no corre dos veces)
// y la borra si el resto falla, para poder reintentar (SPEC §13.6).
func runInit(ctx context.Context, cfg config.Config, email, name string) error {
	if email == "" || name == "" {
		return errors.New("init requires KUDAWIKI_INIT_EMAIL and KUDAWIKI_INIT_NAME (deploy/.env)")
	}
	// Con una base ya creada, una llave nueva no abriría sus secretos: se niega antes de tocar nada.
	if exists(cfg.DBPath()) {
		return fmt.Errorf("there is already a database at %s: init only creates new installations", cfg.DBPath())
	}
	password, err := readPassword()
	if err != nil {
		return err
	}
	if err := crypto.GenerateMasterKey(cfg.MasterKeyFile); err != nil {
		return err
	}
	if err := initDB(ctx, cfg, email, name, password); err != nil {
		// La base no existía al empezar (se miró arriba): la que quedó a medias es de esta corrida.
		for _, f := range []string{cfg.MasterKeyFile, cfg.DBPath(), cfg.DBPath() + "-wal", cfg.DBPath() + "-shm"} {
			// #nosec G703 -- ruta de la configuración que da quien opera la CLI, no un usuario de la wiki
			os.Remove(f)
		}
		return consoleError(err, cfg)
	}
	// La llave de respaldo (§13.3): aparte de la MASTER_KEY, para la copia que sale del servidor.
	if err := backup.GenerateKey(cfg.Backup.KeyFile); err != nil && !errors.Is(err, os.ErrExist) {
		return err
	}
	fmt.Println("kudawiki initialized; back up the master key separately from the data:", cfg.MasterKeyFile)
	fmt.Println("and the backup key, without which the offsite copies cannot be read:", cfg.Backup.KeyFile)
	return nil
}

// checkInstalled dice qué falta antes de arrancar. Sin la base tampoco se sigue: abrirla crearía
// una vacía, y una wiki que perdió sus datos parecería sana.
func checkInstalled(cfg config.Config) error {
	_, keyErr := crypto.LoadMasterKey(cfg.MasterKeyFile)
	noKey, hasDB := errors.Is(keyErr, os.ErrNotExist), exists(cfg.DBPath())
	switch {
	case noKey && !hasDB:
		return fmt.Errorf("there is no wiki here: %s and %s do not exist. "+
			"New installation: run `kudawiki init` (Docker: `docker compose run --rm init`). "+
			"If there was a wiki, its data was deleted (Docker: the volumes were removed and created again, empty): "+
			"run init and then restore a backup from the panel, with the master.key of that wiki", cfg.DBPath(), cfg.MasterKeyFile)
	case noKey:
		return fmt.Errorf("the database %s exists but its master key %s is missing: "+
			"put your copy of master.key back there, or rebuild it with `kudawiki masterkey combine`; init cannot recreate it (Docker: the steps are in manual/INSTALAR.md, \"Si la wiki no arranca\")",
			cfg.DBPath(), cfg.MasterKeyFile)
	case keyErr != nil:
		return keyErr
	case !hasDB:
		return fmt.Errorf("the master key is in place but the database %s is missing: "+
			"put a backup back with `kudawiki restore <file>`", cfg.DBPath())
	}
	return nil
}

// exists da por presente lo que no se puede mirar (permisos): solo falta lo que seguro no está.
func exists(path string) bool {
	// #nosec G703 -- ruta de la configuración que da quien opera la CLI, no un usuario de la wiki
	_, err := os.Stat(path)
	return !errors.Is(err, os.ErrNotExist)
}

func initDB(ctx context.Context, cfg config.Config, email, name, password string) error {
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Migrate(ctx); err != nil {
		return err
	}
	// El alta del primer superadmin es de la consola, no de una persona en la wiki: no se audita.
	svc, err := auth.NewService(repo.New(db), audit.NewRecorder(repo.New(db), time.Now, slog.Default()), time.Now)
	if err != nil {
		return err
	}
	if err := svc.CreateSuperadmin(ctx, email, name, password); err != nil {
		return err
	}
	// El área General (§3.6): lo que toda la empresa lee, con el superadmin de admin. Así una
	// cuenta nueva sin otras áreas ya tiene algo que ver.
	store := repo.New(db)
	u, err := store.UserByEmail(ctx, strings.TrimSpace(email))
	if err != nil {
		return err
	}
	_, err = store.CreateDefaultArea(ctx, u.ID)
	return err
}

// readPassword nunca acepta la contraseña por flag (quedaría en el historial de la shell).
func readPassword() (string, error) {
	if !term.IsTerminal(int(os.Stdin.Fd())) {
		line, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil && !errors.Is(err, io.EOF) {
			return "", err
		}
		return strings.TrimRight(line, "\r\n"), nil
	}
	fmt.Fprint(os.Stderr, "Password: ")
	p1, err := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprint(os.Stderr, "\nRepeat password: ")
	p2, err2 := term.ReadPassword(int(os.Stdin.Fd()))
	fmt.Fprintln(os.Stderr)
	if err := errors.Join(err, err2); err != nil {
		return "", err
	}
	if string(p1) != string(p2) {
		return "", errors.New("passwords do not match")
	}
	return string(p1), nil
}

func runServe(ctx context.Context, cfg config.Config, insecureHTTP bool) error {
	logger := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(logger) // lo que registra un paquete sin logger propio sale igual en JSON

	// /metrics solo para las redes configuradas (§13.5); sin ninguna, no responde a nadie.
	var collector *metrics.Collector
	if len(cfg.Metrics.AllowCIDRs) > 0 {
		var err error
		if collector, err = metrics.New(cfg.Metrics.AllowCIDRs); err != nil {
			return err
		}
	}

	// TLS obligatorio fuera de localhost (§21.2.1): antes de tocar nada.
	warning, err := cfg.CheckTransport(insecureHTTP)
	if err != nil {
		return err
	}
	if warning != "" {
		logger.Warn(warning, "base_url", cfg.BaseURL)
	}

	// Sin llave no se arranca: sin ella la contraseña SMTP guardada y los sellados serían
	// ilegibles (SPEC §6.3). Se mira antes de migrar; su versión, después (masterkey.Load).
	if err := checkInstalled(cfg); err != nil {
		return err
	}
	// "Restaurar" del panel: el respaldo marcado se restaura aquí, con la base todavía cerrada.
	restored := restorePending(cfg, logger)
	// El panel apaga el servidor para restaurar; main sale con un código que el supervisor reinicia.
	ctx, stopServe := context.WithCancel(ctx)
	defer stopServe()
	var restartRequested atomic.Bool
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer db.Close()
	// Con migraciones pendientes, primero un respaldo de la base (SPEC §13.9): para volver atrás
	// se restaura. Una base de un binario más nuevo no se toca y el servicio no arranca.
	preMigrate, err := backupBeforeMigrate(ctx, db, cfg, logger)
	if err != nil {
		return err
	}
	if err := db.Migrate(ctx); err != nil {
		if preMigrate != "" {
			return fmt.Errorf("%w (nothing was left half-applied; the backup is %s)", err, preMigrate)
		}
		return err
	}
	store := repo.New(db)
	// Una instalación de antes del área General la recibe al actualizar, una sola vez (§3.6).
	if created, err := store.EnsureDefaultArea(ctx); err != nil {
		return err
	} else if created {
		logger.Info("created the General area for the whole company")
	}
	masterKey, err := masterkey.Load(ctx, store, cfg.MasterKeyFile)
	if err != nil {
		return err
	}
	if restored != nil {
		if err := jobs.SaveRun(ctx, store, jobs.BackupRestoreJob, *restored); err != nil {
			return err
		}
		audit.NewRecorder(store, time.Now, logger).Record(ctx, audit.Event{Action: audit.BackupRestore, TargetType: "backup",
			TargetID: restored.File, System: "restart", Meta: map[string]any{"ok": restored.OK, "error": restored.Error}})
	}
	// Páginas sin indexar (las de antes de la búsqueda, o un índice dañado): se reconstruye al
	// arrancar, porque el índice es derivado (SPEC §9.7).
	if stale, err := store.IndexStale(ctx); err != nil {
		return err
	} else if stale {
		logger.Info("rebuilding search index")
		if err := store.RebuildIndex(ctx, wiki.IndexDoc); err != nil {
			return err
		}
	}
	rec := audit.NewRecorder(store, time.Now, logger)
	quizzes := quiz.NewService(store, rec, time.Now)
	if preMigrate != "" { // recién ahora: antes de migrar, la tabla de auditoría podía no existir
		rec.Record(ctx, audit.Event{Action: audit.BackupRun, TargetType: "backup", TargetID: filepath.Base(preMigrate), System: "pre_migrate",
			Meta: map[string]any{"kind": string(backup.PreMigrate)}})
	}
	svc, err := auth.NewService(store, rec, time.Now)
	if err != nil {
		return err
	}
	base, _ := url.Parse(cfg.BaseURL) // validada en config.Load
	files := media.NewService(store, rec, cfg.StorageDir(), cfg.Upload.MaxBytes)
	b := cfg.Branding
	brand, err := branding.NewService(store, rec, branding.Patch{Title: b.Title, Company: b.Company, ColorPrimary: b.ColorPrimary,
		ColorHeader: b.ColorHeader, ColorSidebar: b.ColorSidebar, LoginMessage: b.LoginMessage, ShowPoweredBy: b.ShowPoweredBy})
	if err != nil {
		return err
	}
	m := cfg.SMTP
	mailer, err := mail.NewService(store, brand, rec, masterKey, mail.Patch{Host: m.Host, Port: m.Port, Security: m.Security,
		Username: m.Username, Password: m.Password, From: m.From}, kudawiki.I18n(), cfg.BaseURL, time.Now)
	if err != nil {
		return err
	}
	areas := workspace.NewService(store, rec, logger)
	// La baja de usuarios (§8.4): la usan el panel, el job diario y la sincronización del directorio.
	leaving := offboarding.NewService(store, files, rec, masterKey.Key,
		offboarding.Config{Grace: cfg.OffboardingGrace(), PseudonymizeAfter: cfg.PseudonymizeAfter()}, time.Now, logger)
	directory, err := newDirectory(cfg, store, rec, masterKey, directoryDeps{areas: areas, leaving: leaving, mailer: mailer, log: logger})
	if err != nil {
		return err
	}
	directory.LogInsecure(ctx)
	svc.SetDirectory(directory)
	svc.SetSecondFactor(auth.SecondFactor{Key: masterKey, Enforce: auth.MFAPolicy(cfg.Auth.TOTP.EnforceFor), BaseURL: cfg.BaseURL})
	if !svc.PasskeysAvailable() {
		logger.Warn("passkeys disabled: base_url needs https and a domain name (or http://localhost)", "base_url", cfg.BaseURL)
	}
	svc.SetEmail(auth.Email{Mail: mailer, BaseURL: cfg.BaseURL, PasswordReset: cfg.Auth.Local.PasswordReset,
		ResetTTL: cfg.ResetTTL(), InviteTTL: cfg.InviteTTL(), Log: logger})

	// Respaldos (§13.3, F8-B): el job diario lee su configuración del panel en cada vuelta; lo que
	// fija el archivo gana. Un destino externo del archivo se valida al arrancar, como antes: la
	// llave de respaldo es obligatoria para subir.
	fixed, err := backupFixed(cfg)
	if err != nil {
		return err
	}
	backupsSvc := backups.NewService(store, rec, masterKey, backups.Options{Fixed: fixed, DB: db.Read, StorageDir: cfg.StorageDir(),
		Dir: cfg.BackupDir(), KeyFile: cfg.Backup.KeyFile, Notify: backupNotice(store, mailer, cfg.BaseURL, logger), Now: time.Now, Log: logger,
		Restart: func() { restartRequested.Store(true); stopServe() }})
	// La copia de la auditoría fuera de la wiki (§11.2).
	sink, err := auditSink(cfg)
	if err != nil {
		return err
	}
	// Los jobs terminan antes de cerrar la BD: este defer corre antes que el de db.Close.
	jobCtx, stopJobs := context.WithCancel(ctx)
	var jobsDone sync.WaitGroup
	job := func(name string, run func(context.Context)) {
		jobsDone.Go(func() { supervise(jobCtx, logger, name, run) })
	}
	job("purge", jobs.Purge{Store: store, Files: files, Audit: rec, Retention: cfg.TrashRetention(), AuditRetention: cfg.AuditRetention(),
		QuizRetention: cfg.QuizRetention(),
		Now:           time.Now, Log: logger}.Daily)
	job("mail", func(ctx context.Context) { mailer.Run(ctx, logger) })
	pages := wiki.NewService(store, rec)
	props := proposals.NewService(store, pages, rec)
	notes := notify.NewService(store, mailer, props, masterKey.Key, cfg.BaseURL, cfg.EmailDelay(), cfg.RemindAfter(), time.Now)
	job("notify", func(ctx context.Context) { notes.Run(ctx, logger) })
	// Completa las bajas que vencieron y seudonimiza la auditoría (§8.4, §13.10).
	job("offboarding", leaving.Daily)
	job("ldap_sync", directory.Run)
	job("backups", backupsSvc.Daily)
	access := accessreview.NewService(store, rec, mailer, cfg.AccessReviewEvery(), cfg.BaseURL, time.Now)
	job("access_review", func(ctx context.Context) { access.Run(ctx, logger) })
	lifecycle := workspace.NewLifecycle(store, rec, mailer, cfg.StorageDir(), cfg.DeleteGrace(), time.Now, logger)
	job("area_lifecycle", lifecycle.Run)
	if sink != nil {
		job("audit_forward", audit.Forwarder{Store: store, Sink: sink, Interval: 2 * time.Second, Log: logger}.Run)
	}
	defer func() { stopJobs(); jobsDone.Wait() }()

	editing := presence.NewHub()
	srv := &http.Server{
		Addr: cfg.Listen,
		Handler: httpapi.New(httpapi.Deps{Auth: svc, Workspaces: areas, Wiki: pages, Proposals: props, Notify: notes, Drafts: store, Presence: editing,
			Shares: shares.NewService(store, rec, logger), AccessReview: access, Lifecycle: lifecycle,
			Transfer: transfer.NewService(store, files, rec, logger),
			Metrics:  collector,
			// 64 MiB alcanzan para miles de páginas; lo que no entra se vuelve a renderizar.
			RenderCache: wiki.NewRenderCache(64 << 20),
			Clock:       &health.Clock{Server: cfg.Time.NTPServer, Now: time.Now},
			AreaIO:      areaio.NewService(store, pages, files, rec, time.Now),
			Backups:     backupsSvc,
			Sponsor:     sponsor.NewService(store, rec, time.Now),
			Sealed:      sealed.NewService(store, files, rec, masterKey, logger, time.Now),
			Personal:    personal.NewService(store, pages, props, files, rec), Reading: reading.NewService(store, quizzes, rec, time.Now), Quizzes: quizzes, Offboarding: leaving,
			RemindAfter: cfg.RemindAfter(), TrustProxy: cfg.TrustProxy, Audit: rec, Media: files, Branding: brand, Mail: mailer, LDAP: directory, Read: store, DB: db, UI: kudawiki.UI(), BaseURL: base, TrashRetention: cfg.TrashRetention(), StorageDir: cfg.StorageDir(), Log: logger}),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
		// TLS 1.2 como mínimo; Go prefiere 1.3 cuando el navegador lo ofrece (§21.2.1).
		TLSConfig: &tls.Config{MinVersion: tls.VersionTLS12},
	}
	// Shutdown espera a que terminen las peticiones; los avisos de edición abiertos no terminan
	// solos (§4.11).
	srv.RegisterOnShutdown(editing.Close)
	errc := make(chan error, 1)
	go func() {
		if cfg.TLS.CertFile != "" {
			errc <- srv.ListenAndServeTLS(cfg.TLS.CertFile, cfg.TLS.KeyFile)
			return
		}
		errc <- srv.ListenAndServe()
	}()
	logger.Info("listening", "version", version, "addr", cfg.Listen, "base_url", cfg.BaseURL)

	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	shutdown, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdown); err != nil {
		return err
	}
	if restartRequested.Load() {
		return errRestart
	}
	return nil
}

// backupFixed es la configuración de respaldos que trae el archivo (§13.3): lo que fija gana
// sobre el panel. Un destino externo completo en el archivo se valida al arrancar y exige la llave
// de respaldo, como antes de F8-B.
// restartPause es lo que espera un job para volver a arrancar después de un panic.
var restartPause = time.Minute

// supervise corre un job hasta que ctx termina. Los jobs leen datos de afuera (el directorio, el
// SMTP, S3) y un panic en una goroutine sin recover tumba la wiki entera; aquí queda en el log y
// el job vuelve a arrancar (revisión KW-04). Si termina sin panic, no se relanza.
func supervise(ctx context.Context, log *slog.Logger, name string, run func(context.Context)) {
	for {
		panicked := func() (panicked bool) {
			defer func() {
				if p := recover(); p != nil {
					log.Error("job panic", "job", name, "panic", p, "stack", string(debug.Stack()))
					panicked = true
				}
			}()
			run(ctx)
			return false
		}()
		if !panicked {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(restartPause):
		}
	}
}
