package main

// Comandos del directorio: el armado del servicio LDAP y `kudawiki ldap sync` (§8.6).

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"time"

	"github.com/athomo001/kudawiki"
	"github.com/athomo001/kudawiki/internal/audit"
	"github.com/athomo001/kudawiki/internal/branding"
	"github.com/athomo001/kudawiki/internal/config"
	"github.com/athomo001/kudawiki/internal/crypto"
	"github.com/athomo001/kudawiki/internal/database"
	"github.com/athomo001/kudawiki/internal/ldap"
	"github.com/athomo001/kudawiki/internal/mail"
	"github.com/athomo001/kudawiki/internal/masterkey"
	"github.com/athomo001/kudawiki/internal/media"
	"github.com/athomo001/kudawiki/internal/offboarding"
	"github.com/athomo001/kudawiki/internal/repo"
	"github.com/athomo001/kudawiki/internal/workspace"
)

// newDirectory arma el servicio del directorio con la configuración del archivo y lo que la
// sincronización necesita: la baja de §8.4 y el aviso a los superadmins (§8.3.4). Lo usan serve
// y `kudawiki ldap sync`.
func newDirectory(cfg config.Config, store *repo.Repo, rec *audit.Recorder, masterKey crypto.MasterKey, deps directoryDeps) (*ldap.Service, error) {
	areas, leaving, mailer, logger := deps.areas, deps.leaving, deps.mailer, deps.log
	l := cfg.Auth.LDAP
	bindPassword, err := cfg.LDAPBindPassword()
	if err != nil {
		return nil, err
	}
	directory, err := ldap.NewService(store, areas, rec, masterKey, ldap.Patch{Enabled: l.Enabled, Flavor: l.Flavor, URLs: l.URLs,
		StartTLS: l.StartTLS, CAFile: l.CAFile, InsecureSkipVerify: l.InsecureSkipVerify, BindDN: l.BindDN, BindPassword: bindPassword,
		DomainNetbios: l.DomainNetbios, UserBaseDN: l.UserBaseDN, UserFilter: l.UserFilter, LoginAttrs: l.LoginAttrs, GroupBaseDN: l.GroupBaseDN,
		Attrs: &ldap.AttrsPatch{Email: l.Attrs.Email, Name: l.Attrs.Name, GUID: l.Attrs.GUID, Photo: l.Attrs.Photo}, DisabledFilter: l.DisabledFilter,
		GroupMemberFilter: l.GroupMemberFilter, Timeout: l.Timeout, PasswordHelpURL: l.PasswordHelpURL, PrecreateUsers: l.PrecreateUsers,
		SyncInterval: l.Sync.Interval, SyncMaxRemovalRatio: l.Sync.MaxRemovalRatio},
		time.Now, logger)
	if err != nil {
		return nil, err
	}
	directory.SetOffboarding(leaving)
	directory.SetMail(mailer, cfg.BaseURL)
	return directory, nil
}

type directoryDeps struct {
	areas   *workspace.Service
	leaving *offboarding.Service
	mailer  *mail.Service
	log     *slog.Logger
}

// runLDAPSync sincroniza con el directorio desde la consola (§8.3.3), con el servidor corriendo
// o no: SQLite serializa a los dos escritores. Con --dry-run solo muestra lo que haría. Las
// salvaguardas (§8.3.4) no se pueden forzar desde acá: forzar pide reautenticarse en el panel.
func runLDAPSync(ctx context.Context, cfg config.Config, args []string, dryRun bool) error {
	if len(args) != 1 || args[0] != "sync" {
		return errors.New("usage: kudawiki ldap sync [--dry-run]")
	}
	// #nosec G703 -- ruta que da quien opera la CLI, no un usuario de la wiki
	if _, err := os.Stat(cfg.DBPath()); err != nil {
		return fmt.Errorf("no database at %s (run `kudawiki init` first)", cfg.DBPath())
	}
	db, err := database.Open(cfg.DBPath())
	if err != nil {
		return err
	}
	defer db.Close()
	if pending, err := db.Pending(ctx); err != nil {
		return err
	} else if len(pending) > 0 {
		return errors.New("the database has pending migrations: start the server once to apply them")
	}
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	store := repo.New(db)
	masterKey, err := masterkey.Load(ctx, store, cfg.MasterKeyFile)
	if err != nil {
		return err
	}
	rec := audit.NewRecorder(store, time.Now, logger)
	b := cfg.Branding
	brand, err := branding.NewService(store, rec, branding.Patch{Title: b.Title, Company: b.Company, ColorPrimary: b.ColorPrimary,
		ColorHeader: b.ColorHeader, ColorSidebar: b.ColorSidebar, LoginMessage: b.LoginMessage, ShowPoweredBy: b.ShowPoweredBy})
	if err != nil {
		return err
	}
	m := cfg.SMTP
	// El correo queda en la cola; lo envía el servidor.
	mailer, err := mail.NewService(store, brand, rec, masterKey, mail.Patch{Host: m.Host, Port: m.Port, Security: m.Security,
		Username: m.Username, Password: m.Password, From: m.From}, kudawiki.I18n(), cfg.BaseURL, time.Now)
	if err != nil {
		return err
	}
	files := media.NewService(store, rec, cfg.StorageDir(), cfg.Upload.MaxBytes)
	leaving := offboarding.NewService(store, files, rec, masterKey.Key,
		offboarding.Config{Grace: cfg.OffboardingGrace(), PseudonymizeAfter: cfg.PseudonymizeAfter()}, time.Now, logger)
	directory, err := newDirectory(cfg, store, rec, masterKey,
		directoryDeps{areas: workspace.NewService(store, rec, logger), leaving: leaving, mailer: mailer, log: logger})
	if err != nil {
		return err
	}
	rep, err := directory.Sync(ctx, ldap.SyncOptions{Trigger: "cli", DryRun: dryRun})
	if err != nil {
		return err
	}
	printSyncReport(rep)
	if rep.Aborted != "" {
		return errors.New("the sync was aborted and nothing was applied; review it in the panel, where it can be forced")
	}
	return nil
}

func printSyncReport(r ldap.SyncReport) {
	if r.DryRun {
		fmt.Println("dry run: nothing was applied")
	}
	fmt.Printf("groups: %d, people in mapped groups: %d\n", r.Groups, r.People)
	fmt.Printf("accounts created: %d, updated: %d\n", r.Created, r.Updated)
	fmt.Printf("memberships added: %d, changed: %d, removed: %d of %d (%.0f%%, limit %.0f%%)\n",
		r.Added, r.Changed, r.Removed, r.Managed, r.Ratio*100, r.MaxRatio*100)
	for _, l := range r.Deactivated {
		fmt.Printf("deactivated: %s <%s> (%s)\n", l.Name, l.Email, l.Reason)
	}
	for _, c := range r.Conflicts {
		fmt.Println("not created, the email belongs to another account:", c)
	}
	switch r.Aborted {
	case "removal_ratio":
		fmt.Println("aborted: it would remove more memberships than allowed")
	case "empty_group":
		fmt.Println("aborted: the group came back empty:", r.Group)
	case "truncated":
		fmt.Println("aborted: the group is too large to read whole:", r.Group)
	}
}
