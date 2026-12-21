package wiki

import (
	"bytes"
	"regexp"
	"sort"
	"strconv"
	"strings"

	chromahtml "github.com/alecthomas/chroma/v2/formatters/html"
	"github.com/microcosm-cc/bluemonday"
	"github.com/yuin/goldmark"
	highlighting "github.com/yuin/goldmark-highlighting/v2"
	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/extension"
	"github.com/yuin/goldmark/parser"
)

// Heading es una entrada del índice lateral del lector (SPEC §15).
type Heading struct {
	Level int    `json:"level"`
	ID    string `json:"id"`
	Text  string `json:"text"`
}

// CommonMark + tablas, listas de tareas, notas al pie (SPEC §4.1) y las extensiones de §4.10.
// El resaltado usa clases y no estilos en línea: la CSP no permite 'unsafe-inline' (§14.5).
var md = goldmark.New(
	goldmark.WithExtensions(
		extension.GFM, extension.Footnote, kudawikiExtensions{},
		highlighting.NewHighlighting(highlighting.WithFormatOptions(chromahtml.WithClasses(true))),
	),
	goldmark.WithParserOptions(parser.WithAutoHeadingID()),
)

// HeadingIDPrefix va delante del id de cada título en el HTML; el ancla (#instalacion) no lo
// lleva. ui/src/lib/router.svelte.ts tiene el mismo valor.
const HeadingIDPrefix = "h-"

// policy es la única puerta entre el Markdown de un usuario y el navegador de otro: el HTML
// crudo, los on*, javascript:, data: y los estilos en línea no pasan (SPEC §4.1, §4.4, §17).
var policy = func() *bluemonday.Policy {
	p := bluemonday.UGCPolicy()
	safeToken := regexp.MustCompile(`^[a-zA-Z0-9:_ -]+$`)
	p.AllowAttrs("class").Matching(safeToken).OnElements("span", "code", "pre", "div", "li", "ul", "ol", "input", "sup", "a", "section", "p")
	p.AllowAttrs("id").Matching(safeToken).OnElements("h1", "h2", "h3", "h4", "h5", "h6", "li", "sup", "a")
	// Posición de imagen (§4.4): solo las tres de Wiki.js.
	p.AllowAttrs("class").Matching(regexp.MustCompile(`^align-(left|center|right)$`)).OnElements("img")
	p.AllowAttrs("type").Matching(regexp.MustCompile(`^checkbox$`)).OnElements("input")
	p.AllowAttrs("checked", "disabled").OnElements("input")
	p.AllowElements("section", "details", "summary", "kbd")
	// El <label> de las tareas (accesibilidad): bluemonday quita un elemento sin atributos si no
	// se le permite así de forma explícita.
	p.AllowNoAttrs().OnElements("label")
	// Solo números: es la línea de origen que pone markSourceLines, no algo que escriba el autor.
	p.AllowAttrs("data-line").Matching(regexp.MustCompile(`^[0-9]{1,7}$`)).Globally()
	return p
}()

// Render convierte Markdown en HTML saneado y devuelve el índice (h2 y h3).
func Render(markdown string, opts Options) (string, []Heading, error) {
	doc, src := parse(markdown, &opts)
	if opts.SourceLines {
		markSourceLines(doc, src)
	}

	var buf bytes.Buffer
	if err := md.Renderer().Render(&buf, src, doc); err != nil {
		return "", nil, err
	}
	return policy.Sanitize(buf.String()), opts.toc, nil
}

// markSourceLines pone en cada bloque la línea (desde 1) donde empieza en el Markdown. Lo que
// goldmark no dibuja con atributos (el código resaltado, los diagramas) queda sin marca: la
// vista previa interpola entre los vecinos.
func markSourceLines(doc ast.Node, src []byte) {
	starts := []int{0}
	for i, c := range src {
		if c == '\n' {
			starts = append(starts, i+1)
		}
	}
	_ = ast.Walk(doc, func(n ast.Node, entering bool) (ast.WalkStatus, error) {
		if !entering || n.Type() != ast.TypeBlock || n.Kind() == ast.KindDocument {
			return ast.WalkContinue, nil
		}
		if off, ok := firstOffset(n); ok {
			line := sort.Search(len(starts), func(i int) bool { return starts[i] > off })
			n.SetAttributeString("data-line", []byte(strconv.Itoa(line)))
		}
		return ast.WalkContinue, nil
	})
}

// firstOffset es el primer byte del Markdown que cubre un nodo: sus líneas o las de su primer
// descendiente que las tenga (una lista no tiene líneas propias; su primer ítem, sí).
func firstOffset(n ast.Node) (int, bool) {
	switch n := n.(type) {
	case *directive:
		return n.start, true
	case *ast.Text:
		return n.Segment.Start, true
	}
	if n.Type() == ast.TypeBlock && n.Lines().Len() > 0 { // Lines() de un nodo en línea entra en pánico
		return n.Lines().At(0).Start, true
	}
	for c := n.FirstChild(); c != nil; c = c.NextSibling() {
		if off, ok := firstOffset(c); ok {
			return off, true
		}
	}
	return 0, false
}

// headingText es el texto visible de un título, sin la sintaxis Markdown (`código`, **negrita**):
// el índice lateral lo muestra como texto plano y con las comillas invertidas a la vista se veía roto.
func headingText(n ast.Node, src []byte) string {
	var b strings.Builder
	_ = ast.Walk(n, func(c ast.Node, entering bool) (ast.WalkStatus, error) {
		if t, ok := c.(*ast.Text); ok && entering {
			b.Write(t.Segment.Value(src))
		}
		return ast.WalkContinue, nil
	})
	return b.String()
}
