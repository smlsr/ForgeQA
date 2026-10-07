package notify

import (
	"bufio"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net"
	"net/mail"
	"net/smtp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// smtpDouble is a plain-text SMTP server that records what it receives. It
// answers the commands net/smtp sends and nothing else.
type smtpDouble struct {
	ln net.Listener

	// rcptCode, when non-empty, is the reply to every RCPT TO.
	rcptCode string
	// dataCode, when non-empty, is the reply to the end of DATA.
	dataCode string

	mu       sync.Mutex
	sessions int
	mails    []smtpMail
}

type smtpMail struct {
	From, Auth string
	To         []string
	Data       string
}

func newSMTPDouble(t *testing.T) *smtpDouble {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &smtpDouble{ln: ln}
	t.Cleanup(func() { _ = ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(c)
		}
	}()
	return s
}

func (s *smtpDouble) hostPort() (string, int) {
	host, port, _ := net.SplitHostPort(s.ln.Addr().String())
	p, _ := strconv.Atoi(port)
	return host, p
}

func (s *smtpDouble) received() []smtpMail {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]smtpMail(nil), s.mails...)
}

func (s *smtpDouble) sessionCount() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sessions
}

func (s *smtpDouble) serve(c net.Conn) {
	defer c.Close()
	s.mu.Lock()
	s.sessions++
	s.mu.Unlock()
	r := bufio.NewReader(c)
	say := func(format string, a ...any) { fmt.Fprintf(c, format+"\r\n", a...) }
	say("220 smtp.double ESMTP")
	var cur smtpMail
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb := strings.ToUpper(line)
		switch {
		case strings.HasPrefix(verb, "EHLO"):
			say("250-smtp.double")
			say("250 AUTH PLAIN")
		case strings.HasPrefix(verb, "AUTH PLAIN"):
			raw, _ := base64.StdEncoding.DecodeString(strings.TrimSpace(line[len("AUTH PLAIN"):]))
			cur.Auth = strings.ReplaceAll(string(raw), "\x00", "|")
			say("235 ok")
		case strings.HasPrefix(verb, "MAIL FROM:"):
			cur.From = strings.Trim(line[len("MAIL FROM:"):], "<> ")
			say("250 ok")
		case strings.HasPrefix(verb, "RCPT TO:"):
			if s.rcptCode != "" {
				say("%s rejected", s.rcptCode)
				continue
			}
			cur.To = append(cur.To, strings.Trim(line[len("RCPT TO:"):], "<> "))
			say("250 ok")
		case verb == "DATA":
			say("354 go ahead")
			var data strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil {
					return
				}
				if l == ".\r\n" {
					break
				}
				data.WriteString(l)
			}
			if s.dataCode != "" {
				say("%s refused", s.dataCode)
				continue
			}
			cur.Data = data.String()
			s.mu.Lock()
			s.mails = append(s.mails, cur)
			s.mu.Unlock()
			cur = smtpMail{}
			say("250 queued")
		case verb == "QUIT":
			say("221 bye")
			return
		default:
			say("250 ok")
		}
	}
}

func smtpHarness(t *testing.T, s *smtpDouble, mutate ...func(*Config)) *harness {
	t.Helper()
	host, port := s.hostPort()
	return newHarness(t, append([]func(*Config){func(c *Config) {
		c.SMTPHost, c.SMTPPort = host, port
		c.SMTPFrom = "Forge QA <forge-qa@example.test>"
	}}, mutate...)...)
}

func TestNotify_AC5_EmailSendsTextAndHTMLThroughSMTP(t *testing.T) {
	withPII(t, true)
	srv := newSMTPDouble(t)
	h := smtpHarness(t, srv, func(c *Config) {
		c.SMTPUserRef, c.SMTPPassRef = "store:smtp-user", "store:smtp-pass"
	})
	h.secrets.Set("store:smtp-user", "mailer").Set("store:smtp-pass", "fake-smtp-password-for-tests")
	h.secrets.Set("store:team-mail", "QA Team <qa-team@example.test>, lead@example.test")
	h.store.Add(Subscription{ID: "n1", ProjectID: testProject, Channel: ChannelEmail, Event: EventRunFinished, TargetRef: "store:team-mail"})

	payload := finishedPayload()
	payload["ticketRef"] = "FQA-12 reported by jane.doe@example.com"
	if err := h.Send(context.Background(), testProject, EventRunFinished, payload); err != nil {
		t.Fatalf("Send: %v", err)
	}
	mails := srv.received()
	if len(mails) != 1 {
		t.Fatalf("mails = %d, want 1; logs:\n%s", len(mails), h.logs)
	}
	m := mails[0]
	if m.From != "forge-qa@example.test" || len(m.To) != 2 || m.To[0] != "qa-team@example.test" || m.To[1] != "lead@example.test" {
		t.Errorf("envelope = from %q to %v", m.From, m.To)
	}
	if m.Auth != "|mailer|fake-smtp-password-for-tests" {
		t.Errorf("AUTH PLAIN = %q", m.Auth)
	}

	msg, err := mail.ReadMessage(strings.NewReader(m.Data))
	if err != nil {
		t.Fatal(err)
	}
	subj, _ := new(mime.WordDecoder).DecodeHeader(msg.Header.Get("Subject"))
	if !strings.HasPrefix(subj, "[Forge QA] QA run finished - FQA-12") {
		t.Errorf("Subject = %q", subj)
	}
	mediaType, params, err := mime.ParseMediaType(msg.Header.Get("Content-Type"))
	if err != nil || mediaType != "multipart/alternative" {
		t.Fatalf("Content-Type = %q, %v", mediaType, err)
	}
	parts := map[string]string{}
	mr := multipart.NewReader(msg.Body, params["boundary"])
	for {
		p, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(quotedprintable.NewReader(p))
		ct, _, _ := mime.ParseMediaType(p.Header.Get("Content-Type"))
		parts[ct] = string(body)
	}
	if !strings.Contains(parts["text/plain"], "Result: RISK") || !strings.Contains(parts["text/plain"], testConsole+"/qa/runs/01RUN") {
		t.Errorf("text part = %q", parts["text/plain"])
	}
	if !strings.Contains(parts["text/html"], "<td>RISK</td>") {
		t.Errorf("html part = %q", parts["text/html"])
	}
	all := m.Data + parts["text/plain"] + parts["text/html"]
	for _, leak := range []string{"jane.doe@example.com", "LEAK-", "fake-smtp-password-for-tests"} {
		if strings.Contains(all, leak) {
			t.Errorf("mail leaks %q", leak)
		}
	}
	if h.counters.Value(MetricSent, "channel", ChannelEmail, "event", EventRunFinished) != 1 {
		t.Error("sent counter not incremented")
	}
}

func TestNotify_EmailFailureModes(t *testing.T) {
	ctx := context.Background()
	send := func(t *testing.T, h *harness, target string) {
		t.Helper()
		h.secrets.Set("store:to", target)
		h.store.Add(Subscription{ID: "n1", ProjectID: testProject, Channel: ChannelEmail, Event: EventRunFinished, TargetRef: "store:to"})
		if err := h.Send(ctx, testProject, EventRunFinished, finishedPayload()); err != nil {
			t.Fatalf("Send: %v", err)
		}
	}
	failed := func(h *harness) int64 {
		return h.counters.Value(MetricFailed, "channel", ChannelEmail, "event", EventRunFinished)
	}

	t.Run("a permanent 5xx is not retried", func(t *testing.T) {
		srv := newSMTPDouble(t)
		srv.rcptCode = "550"
		h := smtpHarness(t, srv)
		send(t, h, "qa@example.test")
		if srv.sessionCount() != 1 || failed(h) != 1 || len(h.clock.Sleeps()) != 0 {
			t.Errorf("sessions %d, failed %d, sleeps %d; want 1, 1, 0", srv.sessionCount(), failed(h), len(h.clock.Sleeps()))
		}
	})
	t.Run("a temporary 4xx is retried three times", func(t *testing.T) {
		srv := newSMTPDouble(t)
		srv.dataCode = "451"
		h := smtpHarness(t, srv)
		send(t, h, "qa@example.test")
		if srv.sessionCount() != 4 || failed(h) != 1 {
			t.Errorf("sessions %d, failed %d; want 4, 1", srv.sessionCount(), failed(h))
		}
	})
	t.Run("an unreachable server is retried then failed", func(t *testing.T) {
		srv := newSMTPDouble(t)
		h := smtpHarness(t, srv)
		_ = srv.ln.Close()
		send(t, h, "qa@example.test")
		if failed(h) != 1 || len(h.clock.Sleeps()) != 3 {
			t.Errorf("failed %d, sleeps %d; want 1, 3", failed(h), len(h.clock.Sleeps()))
		}
	})
	t.Run("a bad recipient list is permanent", func(t *testing.T) {
		srv := newSMTPDouble(t)
		h := smtpHarness(t, srv)
		send(t, h, "not an address")
		if srv.sessionCount() != 0 || failed(h) != 1 {
			t.Errorf("sessions %d, failed %d; want 0, 1", srv.sessionCount(), failed(h))
		}
	})
	t.Run("no SMTP host configured", func(t *testing.T) {
		h := newHarness(t)
		send(t, h, "qa@example.test")
		if failed(h) != 1 || !strings.Contains(h.logs.String(), "QA_SMTP_HOST") {
			t.Errorf("failed %d; logs:\n%s", failed(h), h.logs)
		}
	})
	t.Run("credentials are never sent over a clear link to a remote host", func(t *testing.T) {
		srv := newSMTPDouble(t)
		host, port := srv.hostPort()
		auth := smtp.PlainAuth("", "mailer", "fake-smtp-password-for-tests", "mail.example.test")
		err := sendSMTP(ctx, net.JoinHostPort(host, strconv.Itoa(port)), "mail.example.test", auth, "a@example.test", []string{"b@example.test"}, []byte("x"))
		if err == nil || !strings.Contains(err.Error(), "unencrypted connection") {
			t.Fatalf("sendSMTP = %v, want PlainAuth to refuse a clear link", err)
		}
		if retryable(err) {
			t.Error("a refused login must not be retried")
		}
		if len(srv.received()) != 0 {
			t.Error("a mail was sent")
		}
	})
	t.Run("a missing SMTP secret is a failure, not a panic", func(t *testing.T) {
		srv := newSMTPDouble(t)
		h := smtpHarness(t, srv, func(c *Config) { c.SMTPUserRef, c.SMTPPassRef = "store:nope", "store:nope2" })
		send(t, h, "qa@example.test")
		if srv.sessionCount() != 0 || failed(h) != 1 {
			t.Errorf("sessions %d, failed %d; want 0, 1", srv.sessionCount(), failed(h))
		}
	})
}

func TestNotify_EmailSubjectCannotInjectHeaders(t *testing.T) {
	msg, err := buildMIME(&mail.Address{Address: "a@example.test"}, []*mail.Address{{Address: "b@example.test"}},
		Message{Subject: "hello\r\nBcc: evil@example.test", Text: "t", Body: []byte("<p>h</p>")}, time.Unix(0, 0))
	if err != nil {
		t.Fatal(err)
	}
	m, err := mail.ReadMessage(strings.NewReader(string(msg)))
	if err != nil {
		t.Fatal(err)
	}
	if m.Header.Get("Bcc") != "" {
		t.Error("subject injected a Bcc header")
	}
}
