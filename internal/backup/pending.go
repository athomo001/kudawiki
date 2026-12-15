package backup

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// pendingFile es la marca que deja "Restaurar" del panel: el nombre del respaldo que el servidor
// restaura al volver a arrancar, antes de abrir la base. Empieza con "." para que List no la vea.
const pendingFile = ".restore-pending"

// MarkPending deja la marca para restaurar name al próximo arranque.
func MarkPending(dir, name string) error {
	return os.WriteFile(filepath.Join(dir, pendingFile), []byte(name), 0o600)
}

// TakePending devuelve la ruta del respaldo marcado y borra la marca antes de restaurar: si la
// restauración falla, el servidor no queda reintentándola en cada arranque. Solo vale un nombre
// de la lista: el contenido de la marca nunca arma otra ruta.
func TakePending(dir string) (string, bool, error) {
	path := filepath.Join(dir, pendingFile)
	raw, err := os.ReadFile(path)
	if errors.Is(err, os.ErrNotExist) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if err := os.Remove(path); err != nil {
		return "", false, err
	}
	name := strings.TrimSpace(string(raw))
	list, err := List(dir)
	if err != nil {
		return "", false, err
	}
	if !slices.ContainsFunc(list, func(e Entry) bool { return e.Name == name }) {
		return "", false, errors.New("the backup to restore is not in the backup folder: " + name)
	}
	return filepath.Join(dir, name), true, nil
}
