// Package smtptest runs a minimal SMTP server for tests of code that sends
// through plugins/smtp.
package smtptest

import (
	"bufio"
	"encoding/base64"
	"net"
	"strings"
	"sync"
	"testing"
)

// Server is a minimal SMTP server for tests. It accepts any login and
// records the last delivery. It speaks no TLS, so send to it with
// smtp.None encryption.
type Server struct {
	net.Listener
	mu         sync.Mutex
	auth       string
	from       string
	recipients []string
	data       string
	// RejectRecipients answers every RCPT with 550.
	RejectRecipients bool
}

// New starts a server on a loopback port, closed when t ends.
func New(t testing.TB) *Server {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{Listener: ln}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go s.serve(conn)
		}
	}()

	return s
}

// Port is the port the server listens on.
func (s *Server) Port() int { return s.Addr().(*net.TCPAddr).Port }

func (s *Server) serve(conn net.Conn) {
	defer conn.Close()
	r := bufio.NewReader(conn)
	reply := func(line string) { conn.Write([]byte(line + "\r\n")) }
	reply("220 test ready")
	for {
		line, err := r.ReadString('\n')
		if err != nil {
			return
		}
		line = strings.TrimRight(line, "\r\n")
		verb := strings.ToUpper(strings.SplitN(line, " ", 2)[0])
		s.mu.Lock()
		switch {
		case verb == "EHLO" || verb == "HELO":
			reply("250-test\r\n250 AUTH PLAIN")
		case verb == "AUTH":
			raw, _ := base64.StdEncoding.DecodeString(strings.TrimPrefix(line, "AUTH PLAIN "))
			s.auth = string(raw)
			reply("235 ok")
		case verb == "MAIL":
			s.from = line
			reply("250 ok")
		case verb == "RCPT":
			if s.RejectRecipients {
				reply("550 no such user")
				break
			}
			s.recipients = append(s.recipients, line)
			reply("250 ok")
		case verb == "DATA":
			reply("354 go ahead")
			s.mu.Unlock()
			var b strings.Builder
			for {
				l, err := r.ReadString('\n')
				if err != nil || l == ".\r\n" {
					break
				}
				b.WriteString(l)
			}
			s.mu.Lock()
			s.data = b.String()
			reply("250 queued")
		case verb == "QUIT":
			reply("221 bye")
			s.mu.Unlock()
			return
		default:
			reply("250 ok")
		}
		s.mu.Unlock()
	}
}

// Delivery is what the server received.
type Delivery struct {
	// Auth is the AUTH PLAIN payload: "\x00user\x00password".
	Auth       string
	From       string
	Recipients []string
	Data       string
}

// Last returns the last delivery.
func (s *Server) Last() Delivery {
	s.mu.Lock()
	defer s.mu.Unlock()
	return Delivery{Auth: s.auth, From: s.from, Recipients: append([]string(nil), s.recipients...), Data: s.data}
}
