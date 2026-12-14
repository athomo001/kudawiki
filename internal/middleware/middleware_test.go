package middleware

import (
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestLogRecover(t *testing.T) {
	log := slog.New(slog.DiscardHandler)

	// Un panic cualquiera es un 500.
	w := httptest.NewRecorder()
	Log(log)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic("x") })).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != http.StatusInternalServerError {
		t.Errorf("panic: code = %d", w.Code)
	}

	// Con la cabecera ya enviada no se escribe otra (revisión KW-09).
	w = httptest.NewRecorder()
	Log(log)(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok"))
		panic("x")
	})).ServeHTTP(w, httptest.NewRequest("GET", "/", nil))
	if w.Code != http.StatusOK {
		t.Errorf("after writing: code = %d", w.Code)
	}

	// http.ErrAbortHandler sigue hasta net/http, que corta la respuesta sin registrar nada.
	defer func() {
		if p := recover(); p != http.ErrAbortHandler {
			t.Errorf("recovered %v, want http.ErrAbortHandler", p)
		}
	}()
	Log(log)(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { panic(http.ErrAbortHandler) })).
		ServeHTTP(httptest.NewRecorder(), httptest.NewRequest("GET", "/", nil))
	t.Error("http.ErrAbortHandler was swallowed")
}
