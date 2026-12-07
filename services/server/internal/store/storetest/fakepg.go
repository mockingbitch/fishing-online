// Package storetest holds fake PostgreSQL servers for tests on machines
// without a database. Each speaks only as much of the protocol as its name
// says. The package is imported by tests only.
package storetest

import (
	"encoding/binary"
	"io"
	"net"
	"sync"
	"testing"
)

// Behaviour is what a fake server does with a connection.
type Behaviour int

const (
	// RefuseLogin answers the startup message with a FATAL ErrorResponse.
	RefuseLogin Behaviour = iota
	// RefuseTLS answers an SSLRequest with 'N' and anything else by closing.
	RefuseTLS
	// DemandGSS answers the startup message by asking for GSSAPI
	// authentication, which the client cannot do.
	DemandGSS
	// SpeakHTTP answers with an HTTP response: the port belongs to
	// something that is not PostgreSQL.
	SpeakHTTP
	// CloseAtOnce accepts the connection and closes it.
	CloseAtOnce
	// FailStatements completes the handshake, then answers every statement
	// with an ERROR.
	FailStatements
	// AnswerPings completes the handshake and answers every simple query
	// with an empty result; enough for a ping.
	AnswerPings
)

// Server is a running fake.
type Server struct {
	Addr string

	mu       sync.Mutex
	accepted int
}

// Accepted returns how many connections the fake has accepted.
func (s *Server) Accepted() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.accepted
}

// Start runs a fake on a free loopback port until the test ends.
func Start(t testing.TB, b Behaviour, code, message string) *Server {
	t.Helper()
	return StartAt(t, "127.0.0.1:0", b, code, message)
}

// StartAt runs a fake on the given address until the test ends.
func StartAt(t testing.TB, addr string, b Behaviour, code, message string) *Server {
	t.Helper()
	ln, err := net.Listen("tcp", addr)
	if err != nil {
		t.Fatalf("listen on %s: %v", addr, err)
	}
	t.Cleanup(func() { ln.Close() })
	s := &Server{Addr: ln.Addr().String()}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			s.mu.Lock()
			s.accepted++
			s.mu.Unlock()
			go serve(conn, b, code, message)
		}
	}()
	return s
}

// RefusingPostgres is Start(RefuseLogin) returning only the address.
func RefusingPostgres(t testing.TB, code, message string) string {
	t.Helper()
	return Start(t, RefuseLogin, code, message).Addr
}

const sslRequestCode = 80877103

func serve(conn net.Conn, b Behaviour, code, message string) {
	defer conn.Close()
	if b == CloseAtOnce {
		return
	}
	// First packet: int32 length (including itself), int32 code, payload.
	startup, ok := readStartup(conn)
	if !ok {
		return
	}
	switch b {
	case SpeakHTTP:
		_, _ = conn.Write([]byte("HTTP/1.1 400 Bad Request\r\nContent-Length: 0\r\n\r\n"))
		return
	case RefuseTLS:
		if startup == sslRequestCode {
			_, _ = conn.Write([]byte{'N'})
		}
		return
	}
	if startup == sslRequestCode {
		// The other behaviours do not do TLS either, but carry on in clear
		// if the client accepts that.
		if _, err := conn.Write([]byte{'N'}); err != nil {
			return
		}
		if _, ok = readStartup(conn); !ok {
			return
		}
	}
	switch b {
	case RefuseLogin:
		_, _ = conn.Write(errorResponse("FATAL", code, message))
		return
	case DemandGSS:
		_, _ = conn.Write(message5('R', 7)) // AuthenticationGSS
		_, _ = io.Copy(io.Discard, conn)
		return
	}

	// Handshake: AuthenticationOk, BackendKeyData, ReadyForQuery.
	hello := message5('R', 0)
	key := []byte{'K', 0, 0, 0, 12, 0, 0, 0, 1, 0, 0, 0, 2}
	hello = append(hello, key...)
	hello = append(hello, readyForQuery()...)
	if _, err := conn.Write(hello); err != nil {
		return
	}
	for {
		// Regular message: type byte, int32 length (including itself).
		var head [5]byte
		if _, err := io.ReadFull(conn, head[:]); err != nil {
			return
		}
		n := int(binary.BigEndian.Uint32(head[1:])) - 4
		if n < 0 || n > 1<<20 {
			return
		}
		if _, err := io.CopyN(io.Discard, conn, int64(n)); err != nil {
			return
		}
		switch head[0] {
		case 'X': // Terminate
			return
		case 'Q', 'S': // simple Query, or Sync ending an extended-protocol batch
			var reply []byte
			if b == FailStatements {
				reply = errorResponse("ERROR", code, message)
			} else if head[0] == 'Q' {
				reply = []byte{'I', 0, 0, 0, 4} // EmptyQueryResponse
			}
			if _, err := conn.Write(append(reply, readyForQuery()...)); err != nil {
				return
			}
		}
	}
}

// readStartup reads a startup-phase packet and returns its request code.
func readStartup(conn net.Conn) (uint32, bool) {
	var head [8]byte
	if _, err := io.ReadFull(conn, head[:]); err != nil {
		return 0, false
	}
	n := int(binary.BigEndian.Uint32(head[:4])) - 8
	if n < 0 || n > 1<<16 {
		return 0, false
	}
	if _, err := io.CopyN(io.Discard, conn, int64(n)); err != nil {
		return 0, false
	}
	return binary.BigEndian.Uint32(head[4:]), true
}

func readyForQuery() []byte { return []byte{'Z', 0, 0, 0, 5, 'I'} }

// message5 builds a message of a type byte and one int32.
func message5(kind byte, value uint32) []byte {
	msg := []byte{kind, 0, 0, 0, 8, 0, 0, 0, 0}
	binary.BigEndian.PutUint32(msg[5:], value)
	return msg
}

// errorResponse builds an ErrorResponse: 'E', int32 length, fields (a type
// byte and a zero-terminated string each), a final zero byte.
func errorResponse(severity, code, message string) []byte {
	var body []byte
	for _, f := range [][2]string{{"S", severity}, {"V", severity}, {"C", code}, {"M", message}} {
		body = append(body, f[0][0])
		body = append(body, f[1]...)
		body = append(body, 0)
	}
	body = append(body, 0)
	msg := []byte{'E', 0, 0, 0, 0}
	binary.BigEndian.PutUint32(msg[1:], uint32(len(body)+4))
	return append(msg, body...)
}
