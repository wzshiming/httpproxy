package httpproxy

import (
	"context"
	"errors"
	"io"
	"net"
	"testing"
	"time"
)

type clientKey struct{}

// TestConnContext checks that the dials and listens for a connection get the context ConnContext made for it.
func TestConnContext(t *testing.T) {
	clients := make(chan any, 1)
	server := NewServer()
	server.Context = context.Background()
	server.ConnContext = func(ctx context.Context, conn net.Conn) context.Context {
		return context.WithValue(ctx, clientKey{}, conn.RemoteAddr().String())
	}
	refused := errors.New("refused by test")
	server.ProxyDial = func(ctx context.Context, _, _ string) (net.Conn, error) {
		clients <- ctx.Value(clientKey{})
		return nil, refused
	}
	address := serveTest(t, server)
	for name, request := range map[string]string{
		"connect": "CONNECT 192.0.2.1:80 HTTP/1.1\r\nHost: 192.0.2.1:80\r\n\r\n",
		"forward": "GET http://192.0.2.1/ HTTP/1.1\r\nHost: 192.0.2.1\r\n\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			for range 2 {
				conn := dialTest(t, address)
				if _, err := io.WriteString(conn, request); err != nil {
					t.Fatal(err)
				}
				select {
				case got := <-clients:
					if got != conn.LocalAddr().String() {
						t.Errorf("client = %v, want %v", got, conn.LocalAddr())
					}
				case <-time.After(5 * time.Second):
					t.Fatal("nothing was asked for")
				}
			}
		})
	}
}

func serveTest(t *testing.T, server *Server) (address string) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { listener.Close() })
	go server.Serve(listener)
	return listener.Addr().String()
}

func dialTest(t *testing.T, address string) net.Conn {
	t.Helper()
	conn, err := net.Dial("tcp", address)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { conn.Close() })
	conn.SetDeadline(time.Now().Add(5 * time.Second))
	return conn
}

// TestConnContextNil checks that a nil context of ConnContext is as if there were no ConnContext.
func TestConnContextNil(t *testing.T) {
	server := NewServer()
	server.Context = context.WithValue(context.Background(), clientKey{}, "server")
	server.ConnContext = func(context.Context, net.Conn) context.Context { return nil }
	if got := server.connContext(nil); got != server.Context {
		t.Errorf("connContext() = %v, want the Context of the server", got)
	}
}
