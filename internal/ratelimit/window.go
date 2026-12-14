// Package ratelimit cuenta intentos por clave en una ventana fija: el tope de logins por IP y de
// segundos pasos (§8.2), los pedidos de restablecimiento (§8.5.1), las contraseñas de los
// sellados (§6.1) y los binds contra el directorio (§8.6.2). Antes había una copia en auth y otra
// en sealed, y QA-14 corrigió solo una (revisión KQ-04).
package ratelimit

import (
	"net/netip"
	"sync"
	"time"
)

// sweepAbove: con más claves que esto, cada intento barre las vencidas, para que la memoria no
// crezca con cada correo o IP distinta que alguien pruebe.
const sweepAbove = 10_000

type count struct {
	n      int
	since  time.Time
	window time.Duration
}

type Window struct {
	now func() time.Time

	mu     sync.Mutex
	counts map[string]count
}

func NewWindow(now func() time.Time) *Window {
	return &Window{now: now, counts: map[string]count{}}
}

// Take reserva un intento de key. Devuelve su número dentro de la ventana o, si ya se llegó a
// limit, cuánto falta para que la ventana venza (y ningún intento).
func (w *Window) Take(key string, limit int, window time.Duration) (n int, retryAfter time.Duration) {
	now := w.now()
	w.mu.Lock()
	defer w.mu.Unlock()
	if len(w.counts) > sweepAbove {
		for k, c := range w.counts {
			if now.Sub(c.since) >= c.window {
				delete(w.counts, k)
			}
		}
	}
	c := w.counts[key]
	if now.Sub(c.since) >= c.window {
		c = count{since: now, window: window}
	}
	if c.n >= limit {
		return 0, c.since.Add(c.window).Sub(now)
	}
	c.n++
	w.counts[key] = c
	return c.n, 0
}

// GiveBack devuelve un intento que no llegó a probar nada (el servidor no respondió, el pedido se
// cortó): no es un fallo de quien intenta.
func (w *Window) GiveBack(key string) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if c, ok := w.counts[key]; ok && c.n > 0 {
		c.n--
		w.counts[key] = c
	}
}

// Forget borra la cuenta de key: después de un acierto, los fallos anteriores no cuentan.
func (w *Window) Forget(key string) {
	w.mu.Lock()
	delete(w.counts, key)
	w.mu.Unlock()
}

// Network es la clave de un tope por IP: la dirección IPv4 tal cual y, en IPv6, su /64. Un
// proveedor le entrega un /64 entero a cada cliente: con la dirección exacta, cada pedido
// tendría su propio tope (revisión KW-05).
func Network(ip string) string {
	a, err := netip.ParseAddr(ip)
	if err != nil || !a.Is6() || a.Is4In6() {
		return ip
	}
	return netip.PrefixFrom(a.WithZone(""), 64).Masked().String()
}
