package httpapi

import "net/http"

// sponsorStatus dice si va el botón de patrocinio y de qué tamaño, en la barra superior y en el
// login, así que no exige sesión. Si hay una de superadmin, agrega la identidad de la instalación;
// nadie lo desbloquea desde la web, solo por consola.
func (a api) sponsorStatus(w http.ResponseWriter, r *http.Request) {
	superadmin := false
	if c, err := r.Cookie(sessionCookie); err == nil {
		if u, err := a.Auth.Authenticate(r.Context(), c.Value); err == nil {
			superadmin = u.IsGlobalAdmin
		}
	}
	st, err := a.Sponsor.Status(r.Context(), superadmin)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	a.json(w, http.StatusOK, st)
}
