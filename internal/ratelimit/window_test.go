package ratelimit

import (
	"testing"
	"time"
)

func TestWindow(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	w := NewWindow(func() time.Time { return now })

	for i := 1; i <= 3; i++ {
		if n, retry := w.Take("a", 3, time.Minute); n != i || retry != 0 {
			t.Fatalf("take %d = %d, %v", i, n, retry)
		}
	}
	now = now.Add(20 * time.Second)
	if n, retry := w.Take("a", 3, time.Minute); n != 0 || retry != 40*time.Second {
		t.Fatalf("over the limit = %d, %v", n, retry)
	}
	if n, _ := w.Take("b", 3, time.Minute); n != 1 {
		t.Errorf("another key shares the count: %d", n)
	}

	// Lo que no se llegó a probar se devuelve; un acierto borra la cuenta.
	w.GiveBack("a")
	if n, _ := w.Take("a", 3, time.Minute); n != 3 {
		t.Errorf("after GiveBack = %d", n)
	}
	w.Forget("a")
	if n, _ := w.Take("a", 3, time.Minute); n != 1 {
		t.Errorf("after Forget = %d", n)
	}

	// Al vencer la ventana, la cuenta vuelve a empezar.
	now = now.Add(time.Minute)
	if n, _ := w.Take("b", 3, time.Minute); n != 1 {
		t.Errorf("after the window = %d", n)
	}
}

// Las claves vencidas se barren cuando hay muchas: probar correos distintos no llena la memoria.
func TestWindowSweeps(t *testing.T) {
	now := time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)
	w := NewWindow(func() time.Time { return now })
	for i := range sweepAbove + 1 {
		w.Take(string(rune(i)), 1, time.Minute)
	}
	now = now.Add(time.Minute)
	w.Take("x", 1, time.Minute)
	if len(w.counts) != 1 {
		t.Errorf("%d keys left after the sweep", len(w.counts))
	}
}

func TestNetwork(t *testing.T) {
	for ip, want := range map[string]string{
		"10.0.0.1":            "10.0.0.1",
		"2001:db8::1":         "2001:db8::/64",
		"2001:db8::ffff:1":    "2001:db8::/64",
		"2001:db9::1":         "2001:db9::/64",
		"::ffff:10.0.0.1":     "::ffff:10.0.0.1", // IPv4 escrita como IPv6: es una sola dirección
		"fe80::1%eth0":        "fe80::/64",
		"no es una dirección": "no es una dirección",
	} {
		if got := Network(ip); got != want {
			t.Errorf("Network(%q) = %q, want %q", ip, got, want)
		}
	}
}
