// notices arma THIRD_PARTY_NOTICES.txt: el copyright y la licencia de todo lo de terceros que
// va dentro del binario (las librerías de Go, la biblioteca estándar, las de la interfaz con sus
// fuentes y la lista de contraseñas de SecLists). MIT, BSD, Apache-2.0, OFL e ISC piden que esos
// avisos viajen con el programa (ADR-0015). Lo corren `make notices` y release.yml, después de
// `make ui`: lee el caché de módulos de Go y ui/node_modules.
//
//	go run .github/scripts/notices.go > THIRD_PARTY_NOTICES.txt
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
)

// Lo que vite.config.ts reemplaza por un sustituto: no llega al binario.
var excluded = map[string]bool{"elkjs": true}

var licenseFile = regexp.MustCompile(`(?i)^(licen[cs]e|copying|notice)([.-].*)?$`)

type component struct {
	name, version, license, dir string
}

func main() {
	var cs []component
	goroot, err := output("go", "env", "GOROOT")
	check(err)
	cs = append(cs, component{name: "Go (biblioteca estándar)", version: strings.TrimSpace(must(output("go", "env", "GOVERSION"))), dir: goroot})

	mods, err := output("go", "list", "-deps", "-f", "{{with .Module}}{{if not .Main}}{{.Path}}\t{{.Version}}\t{{.Dir}}{{end}}{{end}}", "./cmd/kudawiki")
	check(err)
	seen := map[string]bool{}
	sc := bufio.NewScanner(strings.NewReader(mods))
	for sc.Scan() {
		f := strings.Split(sc.Text(), "\t")
		if len(f) != 3 || seen[f[0]] {
			continue
		}
		seen[f[0]] = true
		cs = append(cs, component{name: f[0], version: f[1], dir: f[2]})
	}

	cmd := exec.Command("pnpm", "licenses", "list", "--prod", "--json")
	cmd.Dir = "ui"
	raw, err := cmd.Output()
	check(err)
	var byLicense map[string][]struct {
		Name     string   `json:"name"`
		Versions []string `json:"versions"`
		Paths    []string `json:"paths"`
	}
	check(json.Unmarshal(raw, &byLicense))
	for lic, pkgs := range byLicense {
		for _, p := range pkgs {
			if excluded[p.Name] {
				continue
			}
			for i, v := range p.Versions {
				cs = append(cs, component{name: p.Name, version: v, license: lic, dir: p.Paths[i]})
			}
		}
	}

	cs = append(cs, component{name: "SecLists (lista de contraseñas comunes)", version: "github.com/danielmiessler/SecLists",
		license: "MIT", dir: "internal/auth/common_passwords.LICENSE"})

	slices.SortFunc(cs[1:], func(a, b component) int { return strings.Compare(a.name+"@"+a.version, b.name+"@"+b.version) })

	w := bufio.NewWriter(os.Stdout)
	defer w.Flush()
	fmt.Fprintln(w, "Kudawiki se distribuye bajo la GNU Affero General Public License v3.0 (ver LICENSE).")
	fmt.Fprintln(w, "Incluye el software de terceros que sigue, cada uno con su aviso de copyright y su licencia.")
	for _, c := range cs {
		texts, err := licenseTexts(c.dir)
		check(err)
		if len(texts) == 0 {
			// Sin archivo de licencia en el paquete: el error frena el release en vez de omitirlo.
			check(fmt.Errorf("%s@%s: no license file in %s", c.name, c.version, c.dir))
		}
		fmt.Fprintf(w, "\n%s\n%s %s", strings.Repeat("=", 78), c.name, c.version)
		if c.license != "" {
			fmt.Fprintf(w, " (%s)", c.license)
		}
		fmt.Fprintln(w)
		for _, t := range texts {
			fmt.Fprintf(w, "%s\n\n%s\n", strings.Repeat("-", 78), strings.TrimSpace(t))
		}
	}
}

// licenseTexts lee los archivos de licencia de una carpeta, o el archivo si path ya es uno.
func licenseTexts(path string) ([]string, error) {
	st, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !st.IsDir() {
		b, err := os.ReadFile(path)
		return []string{string(b)}, err
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return nil, err
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() || !licenseFile.MatchString(e.Name()) || strings.HasSuffix(e.Name(), ".go") {
			continue
		}
		b, err := os.ReadFile(filepath.Join(path, e.Name()))
		if err != nil {
			return nil, err
		}
		out = append(out, string(b))
	}
	return out, nil
}

func output(name string, args ...string) (string, error) {
	b, err := exec.Command(name, args...).Output()
	return strings.TrimSpace(string(b)), err
}

func must(s string, err error) string {
	check(err)
	return s
}

func check(err error) {
	if err != nil {
		fmt.Fprintln(os.Stderr, "notices:", err)
		os.Exit(1)
	}
}
