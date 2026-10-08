package notify

import (
	"bytes"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/lib/ports"
	"bitbucket.org/ttec-digital-ip/hos-forgeqa/pkg/util/clock"
)

const smtpTimeout = 30 * time.Second

// emailAdapter sends multipart/alternative mail (text and HTML) over SMTP.
// The target is a comma-separated recipient list. Credentials are secret
// references resolved per message; without a user reference the mail goes
// unauthenticated.
type emailAdapter struct {
	host, from       string
	port             int
	userRef, passRef string
	secrets          ports.SecretResolver
	clock            clock.Clock
}

func (emailAdapter) Channel() string { return ChannelEmail }

func (a emailAdapter) Deliver(ctx context.Context, target string, m Message) error {
	if a.host == "" {
		return Permanent(errors.New("smtp host is not configured (QA_SMTP_HOST)"))
	}
	to, err := mail.ParseAddressList(target)
	if err != nil || len(to) == 0 {
		return Permanent(errors.New("recipient list is not valid"))
	}
	from, err := mail.ParseAddress(a.from)
	if err != nil {
		return Permanent(errors.New("sender address is not valid (QA_SMTP_FROM)"))
	}
	var auth smtp.Auth
	if a.userRef != "" {
		user, err := a.secrets.Resolve(ctx, a.userRef)
		if err != nil {
			return Permanent(fmt.Errorf("smtp user: %w", err))
		}
		pass, err := resolveSecret(ctx, a.secrets, a.passRef)
		if err != nil {
			return Permanent(fmt.Errorf("smtp password: %w", err))
		}
		auth = smtp.PlainAuth("", user, pass, a.host)
	}
	msg, err := buildMIME(from, to, m, a.clock.Now())
	if err != nil {
		return Permanent(err)
	}
	rcpt := make([]string, len(to))
	for i, t := range to {
		rcpt[i] = t.Address
	}
	return classifySMTP(sendSMTP(ctx, net.JoinHostPort(a.host, strconv.Itoa(a.port)), a.host, auth, from.Address, rcpt, msg))
}

func buildMIME(from *mail.Address, to []*mail.Address, m Message, now time.Time) ([]byte, error) {
	var buf bytes.Buffer
	mp := multipart.NewWriter(&buf)
	hdr := func(k, v string) { fmt.Fprintf(&buf, "%s: %s\r\n", k, v) }
	hdr("From", from.String())
	rcpts := make([]string, len(to))
	for i, t := range to {
		rcpts[i] = t.String()
	}
	hdr("To", strings.Join(rcpts, ", "))
	hdr("Subject", mime.QEncoding.Encode("utf-8", oneLine(m.Subject)))
	hdr("Date", now.UTC().Format(time.RFC1123Z))
	hdr("MIME-Version", "1.0")
	hdr("Content-Type", "multipart/alternative; boundary="+mp.Boundary())
	buf.WriteString("\r\n")
	for _, part := range []struct{ ctype, body string }{
		{"text/plain; charset=utf-8", m.Text},
		{"text/html; charset=utf-8", string(m.Body)},
	} {
		w, err := mp.CreatePart(textproto.MIMEHeader{
			"Content-Type":              {part.ctype},
			"Content-Transfer-Encoding": {"quoted-printable"},
		})
		if err != nil {
			return nil, err
		}
		qp := quotedprintable.NewWriter(w)
		if _, err := qp.Write([]byte(part.body)); err != nil {
			return nil, err
		}
		if err := qp.Close(); err != nil {
			return nil, err
		}
	}
	if err := mp.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func oneLine(s string) string { return strings.Join(strings.Fields(s), " ") }

// sendSMTP delivers msg like smtp.SendMail, but dials with a timeout and the
// caller's context, and never sends credentials over a clear-text link to a
// remote host (smtp.PlainAuth refuses).
func sendSMTP(ctx context.Context, addr, host string, auth smtp.Auth, from string, to []string, msg []byte) error {
	ctx, cancel := context.WithTimeout(ctx, smtpTimeout)
	defer cancel()
	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", addr)
	if err != nil {
		return fmt.Errorf("smtp dial: %w", err)
	}
	if dl, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(dl)
	}
	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("smtp greeting: %w", err)
	}
	defer c.Close()
	if ok, _ := c.Extension("STARTTLS"); ok {
		if err := c.StartTLS(&tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}); err != nil {
			return fmt.Errorf("smtp starttls: %w", err)
		}
	}
	if auth != nil {
		if err := c.Auth(auth); err != nil {
			err = fmt.Errorf("smtp auth: %w", err)
			var te *textproto.Error
			if !errors.As(err, &te) {
				return Permanent(err)
			}
			return err
		}
	}
	if err := c.Mail(from); err != nil {
		return fmt.Errorf("smtp mail: %w", err)
	}
	for _, r := range to {
		if err := c.Rcpt(r); err != nil {
			return fmt.Errorf("smtp rcpt: %w", err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if _, err := w.Write(msg); err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("smtp data: %w", err)
	}
	return c.Quit()
}

// classifySMTP marks a permanent SMTP answer (5xx) so it is not retried; a
// 4xx answer and every network error stay retryable.
func classifySMTP(err error) error {
	var te *textproto.Error
	if errors.As(err, &te) && te.Code >= 500 {
		return Permanent(err)
	}
	return err
}
