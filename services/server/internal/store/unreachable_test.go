package store_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/ufj/server/internal/store"
	"github.com/ufj/server/internal/store/storetest"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func deadAddr(t *testing.T) string {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	addr := ln.Addr().String()
	ln.Close()
	return addr
}

// migrate opens a store on the URL and runs the migrations.
func migrate(t *testing.T, url string) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := store.Open(ctx, url)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer db.Close()
	_, err = db.Migrate(ctx, quiet)
	if err == nil {
		t.Fatal("Migrate succeeded against a fake; want an error")
	}
	return err
}

// TestNobodyAnsweredIsUnreachable: the tolerated side. No transport
// connection was established.
func TestNobodyAnsweredIsUnreachable(t *testing.T) {
	t.Run("dead port", func(t *testing.T) {
		err := migrate(t, "postgres://u:p@"+deadAddr(t)+"/db?sslmode=disable&connect_timeout=2")
		if !errors.Is(err, store.ErrUnreachable) {
			t.Fatalf("connection refused: %v, want ErrUnreachable", err)
		}
	})
	t.Run("name does not resolve", func(t *testing.T) {
		// .invalid is reserved and never resolves (RFC 6761).
		err := migrate(t, "postgres://u:p@no-such-database-host.invalid:5432/db?sslmode=disable&connect_timeout=2")
		if !errors.Is(err, store.ErrUnreachable) {
			t.Fatalf("DNS failure: %v, want ErrUnreachable", err)
		}
	})
	t.Run("timeout while dialling", func(t *testing.T) {
		// A dial that never completes: it returns only when its context ends.
		restore := store.SetDialFuncForTest(func(ctx context.Context, _, _ string) (net.Conn, error) {
			<-ctx.Done()
			return nil, &net.OpError{Op: "dial", Net: "tcp", Err: ctx.Err()}
		})
		defer restore()
		start := time.Now()
		err := migrate(t, "postgres://u:p@127.0.0.1:5432/db?sslmode=disable&connect_timeout=1")
		if !errors.Is(err, store.ErrUnreachable) {
			t.Fatalf("dial timeout: %v, want ErrUnreachable", err)
		}
		if time.Since(start) > 20*time.Second {
			t.Fatalf("the dial timeout took %v", time.Since(start))
		}
	})
}

// TestSomebodyAnsweredIsNotUnreachable: as soon as a transport connection
// exists, the database is present. Whatever it then does wrong is fatal.
func TestSomebodyAnsweredIsNotUnreachable(t *testing.T) {
	cases := []struct {
		name      string
		behaviour storetest.Behaviour
		query     string
		wantInErr string
	}{
		{"login refused: unknown database", storetest.RefuseLogin, "sslmode=disable", "3D000"},
		{"TLS refused", storetest.RefuseTLS, "sslmode=require", "TLS"},
		{"authentication method the client lacks", storetest.DemandGSS, "sslmode=disable", ""},
		{"not PostgreSQL (an HTTP server)", storetest.SpeakHTTP, "sslmode=disable", ""},
		{"accepts, then closes", storetest.CloseAtOnce, "sslmode=disable", ""},
		{"handshake fine, first statement fails", storetest.FailStatements, "sslmode=disable", "XX000"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			fake := storetest.Start(t, c.behaviour, "3D000", "database does not exist")
			if c.behaviour == storetest.FailStatements {
				fake = storetest.Start(t, c.behaviour, "XX000", "statement refused by the fake")
			}
			err := migrate(t, "postgres://u:p@"+fake.Addr+"/db?connect_timeout=2&"+c.query)
			if errors.Is(err, store.ErrUnreachable) {
				t.Fatalf("%v is marked unreachable although something answered on the port", err)
			}
			if fake.Accepted() == 0 {
				t.Fatalf("test bug: the fake was never connected to (%v)", err)
			}
			if c.wantInErr != "" && !strings.Contains(err.Error(), c.wantInErr) {
				t.Fatalf("err = %v, want it to mention %q", err, c.wantInErr)
			}
			if c.behaviour == storetest.FailStatements && !strings.Contains(err.Error(), "take migration lock") {
				t.Fatalf("err = %v, want the failure at the migration lock (after a successful connection)", err)
			}
		})
	}
}

// TestPingAgainstAnAnsweringFake checks the fake that other tests use to
// play "the database came back".
func TestPingAgainstAnAnsweringFake(t *testing.T) {
	fake := storetest.Start(t, storetest.AnswerPings, "", "")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	db, err := store.Open(ctx, "postgres://u:p@"+fake.Addr+"/db?sslmode=disable&connect_timeout=2")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	if err := db.Ping(ctx); err != nil {
		t.Fatalf("ping against the answering fake: %v", err)
	}
}
