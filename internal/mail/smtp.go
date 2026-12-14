package mail

import (
	"context"
	"crypto/tls"
	"errors"
	"net"
	"net/smtp"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// sendTimeout es todo lo que puede tardar una entrega, de la conexión al QUIT: un servidor que
// no contesta no deja colgado al panel.
const sendTimeout = 30 * time.Second

// SendError es un fallo de la entrega: el servidor SMTP lo rechazó o no se pudo hablar con él.
// Detail es lo que contestó, para que el superadmin lo vea en el panel.
type SendError struct{ Detail string }

func (e *SendError) Error() string { return "smtp_failed: " + e.Detail }

// deliver entrega un mensaje ya armado. starttls exige que el servidor lo ofrezca: sin él la
// contraseña viajaría en claro. Con none, net/smtp se niega a autenticarse fuera de localhost
// por la misma razón.
func (s *Service) deliver(ctx context.Context, c config, to string, msg []byte) error {
	ctx, cancel := context.WithTimeout(ctx, sendTimeout)
	defer cancel()
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	tlsConfig := &tls.Config{ServerName: c.Host, MinVersion: tls.VersionTLS12, RootCAs: s.roots}
	var conn net.Conn
	var err error
	if c.Security == "tls" {
		conn, err = (&tls.Dialer{Config: tlsConfig}).DialContext(ctx, "tcp", addr)
	} else {
		conn, err = (&net.Dialer{}).DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return &SendError{err.Error()}
	}
	deadline, _ := ctx.Deadline()
	conn.SetDeadline(deadline)
	if err := s.session(conn, c, tlsConfig, to, msg); err != nil {
		conn.Close()
		return &SendError{err.Error()}
	}
	return nil
}

func (s *Service) session(conn net.Conn, c config, tlsConfig *tls.Config, to string, msg []byte) error {
	cl, err := smtp.NewClient(conn, c.Host)
	if err != nil {
		return err
	}
	defer cl.Close()
	// El saludo lleva el nombre de la wiki, no "localhost": algunos servidores lo exigen.
	if u, err := url.Parse(s.baseURL); err == nil && u.Hostname() != "" {
		if err := cl.Hello(u.Hostname()); err != nil {
			return err
		}
	}
	if c.Security == "starttls" {
		if ok, _ := cl.Extension("STARTTLS"); !ok {
			return errors.New("the server does not offer STARTTLS")
		}
		if err := cl.StartTLS(tlsConfig); err != nil {
			return err
		}
	}
	if c.Username != "" {
		var auth smtp.Auth = smtp.PlainAuth("", c.Username, c.password, c.Host)
		if _, mechs := cl.Extension("AUTH"); !slices.Contains(strings.Fields(strings.ToUpper(mechs)), "PLAIN") &&
			slices.Contains(strings.Fields(strings.ToUpper(mechs)), "LOGIN") {
			auth = loginAuth{c.Username, c.password, c.Host}
		}
		if err := cl.Auth(auth); err != nil {
			return err
		}
	}
	if err := cl.Mail(c.From); err != nil {
		return err
	}
	if err := cl.Rcpt(to); err != nil {
		return err
	}
	w, err := cl.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write(msg); err != nil {
		return err
	}
	if err := w.Close(); err != nil {
		return err
	}
	return cl.Quit()
}

// loginAuth es AUTH LOGIN, para servidores que no ofrecen PLAIN, como Outlook y Microsoft 365
// (contestan "504 5.7.4 Unrecognized authentication type"). Como smtp.PlainAuth, no manda la
// contraseña sin cifrado salvo a esta misma máquina.
type loginAuth struct{ user, pass, host string }

func (a loginAuth) Start(srv *smtp.ServerInfo) (string, []byte, error) {
	if !srv.TLS && srv.Name != "localhost" && srv.Name != "127.0.0.1" && srv.Name != "::1" {
		return "", nil, errors.New("unencrypted connection")
	}
	if srv.Name != a.host {
		return "", nil, errors.New("wrong host name")
	}
	return "LOGIN", nil, nil
}

func (a loginAuth) Next(challenge []byte, more bool) ([]byte, error) {
	if !more {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSpace(string(challenge))) {
	case "username:":
		return []byte(a.user), nil
	case "password:":
		return []byte(a.pass), nil
	}
	return nil, errors.New("unexpected AUTH LOGIN challenge: " + string(challenge))
}
