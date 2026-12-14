package wikijs

import (
	"context"
	"database/sql"
	"io/fs"
	"path/filepath"
	"testing"
)

// Wiki.js con DB_TYPE=sqlite: las mismas consultas que en PostgreSQL leen páginas, etiquetas,
// historial y archivos. SQLite guarda booleanos como 0/1 y fechas como texto.
func TestOpenDBSQLite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "wiki.db")
	db, err := sql.Open("sqlite", "file:"+path)
	if err != nil {
		t.Fatal(err)
	}
	// Las columnas y tablas que leen Pages y Assets, con los nombres de Wiki.js 2.x.
	for _, q := range []string{
		`CREATE TABLE pages (id INTEGER PRIMARY KEY, path TEXT, "localeCode" TEXT, title TEXT, description TEXT,
			"isPublished" BOOLEAN, "contentType" TEXT, content TEXT)`,
		`CREATE TABLE tags (id INTEGER PRIMARY KEY, tag TEXT)`,
		`CREATE TABLE "pageTags" (id INTEGER PRIMARY KEY, "pageId" INTEGER, "tagId" INTEGER)`,
		`CREATE TABLE users (id INTEGER PRIMARY KEY, name TEXT)`,
		`CREATE TABLE "pageHistory" (id INTEGER PRIMARY KEY, "pageId" INTEGER, title TEXT, content TEXT,
			"contentType" TEXT, "authorId" INTEGER, "createdAt" TEXT)`,
		`CREATE TABLE "assetFolders" (id INTEGER PRIMARY KEY, name TEXT, slug TEXT, "parentId" INTEGER)`,
		`CREATE TABLE assets (id INTEGER PRIMARY KEY, filename TEXT, "folderId" INTEGER)`,
		`CREATE TABLE "assetData" (id INTEGER PRIMARY KEY, data BLOB)`,
		`INSERT INTO pages VALUES (1, 'ti/vpn', 'es', 'VPN', '', 1, 'markdown', '# VPN nueva')`,
		`INSERT INTO tags VALUES (1, 'red')`,
		`INSERT INTO "pageTags" VALUES (1, 1, 1)`,
		`INSERT INTO users VALUES (1, 'Ana')`,
		`INSERT INTO "pageHistory" VALUES (1, 1, 'VPN', '# VPN vieja', 'markdown', 1, '2024-03-05T10:00:00.000Z')`,
		`INSERT INTO "assetFolders" VALUES (1, 'manuales', 'manuales', NULL)`,
		`INSERT INTO assets VALUES (1, 'red.png', 1)`,
		`INSERT INTO "assetData" VALUES (1, x'89504e47')`,
	} {
		if _, err := db.Exec(q); err != nil {
			t.Fatalf("%s: %v", q, err)
		}
	}
	db.Close()

	src, err := OpenDB("sqlite://" + path)
	if err != nil {
		t.Fatal(err)
	}
	defer src.Close()
	ctx := context.Background()
	pages, err := src.Pages(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(pages) != 1 {
		t.Fatalf("pages = %d, want 1", len(pages))
	}
	p := pages[0]
	if p.Path != "ti/vpn" || !p.Published || p.Content != "# VPN nueva" || len(p.Tags) != 1 || p.Tags[0] != "red" {
		t.Errorf("page = %+v", p)
	}
	if len(p.History) != 1 || p.History[0].Author != "Ana" || p.History[0].At != "2024-03-05" {
		t.Errorf("history = %+v", p.History)
	}
	assets, err := src.Assets(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if data, err := fs.ReadFile(assets, "manuales/red.png"); err != nil || string(data) != "\x89PNG" {
		t.Errorf("asset = %q, %v", data, err)
	}
	// Solo lectura: el importador no puede escribir en la base de Wiki.js.
	if _, err := src.db.Exec(`DELETE FROM pages`); err == nil {
		t.Error("the Wiki.js database was opened for writing")
	}
}
