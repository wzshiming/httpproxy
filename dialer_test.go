package httpproxy

import (
	"bufio"
	"context"
	"io"
	"net"
	"net/http"
	"net/url"
	"testing"
	"time"
)

// connectProxy answers each CONNECT with answer, written at once, then echoes what it reads.
func connectProxy(t *testing.T, answer string) string {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				br := bufio.NewReader(c)
				if _, err := http.ReadRequest(br); err != nil {
					return
				}
				if _, err := c.Write([]byte(answer)); err != nil {
					return
				}
				io.Copy(c, br)
			}()
		}
	}()
	return "http://" + l.Addr().String()
}

// TestDialerKeepsEarlyData checks what a target sends along with the CONNECT response is read from the connection.
func TestDialerKeepsEarlyData(t *testing.T) {
	const banner = "SSH-2.0-test\r\n"
	for name, early := range map[string]string{"target speaks first": banner, "target waits": ""} {
		t.Run(name, func(t *testing.T) {
			d, err := NewDialer(connectProxy(t, "HTTP/1.1 200 Connection established\r\n\r\n"+early))
			if err != nil {
				t.Fatal(err)
			}
			conn, err := d.DialContext(context.Background(), "tcp", "target.test:22")
			if err != nil {
				t.Fatal(err)
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(5 * time.Second))

			// What follows the early data is read from the connection itself.
			if _, err := conn.Write([]byte("ping")); err != nil {
				t.Fatal(err)
			}
			want := early + "ping"
			got := make([]byte, len(want))
			if _, err := io.ReadFull(conn, got); err != nil {
				t.Fatalf("read %q, %v; want %q", got, err, want)
			}
			if string(got) != want {
				t.Fatalf("read %q, want %q", got, want)
			}

			// Half-close still reaches the proxy, which then ends its echo.
			cw, ok := conn.(closeWriter)
			if !ok {
				t.Fatalf("%T cannot half-close", conn)
			}
			if err := cw.CloseWrite(); err != nil {
				t.Fatal(err)
			}
			if _, err := conn.Read(make([]byte, 1)); err != io.EOF {
				t.Fatalf("read after half-close = %v, want EOF", err)
			}
		})
	}
}

func TestDialerCredentials(t *testing.T) {
	for _, user := range []*url.Userinfo{
		url.UserPassword("user", "plain"),
		url.UserPassword("user", "p@s:s/w%4 0?#"),
		url.UserPassword("us@er", "密码"),
		url.User("user"),
	} {
		password, _ := user.Password()
		username, got, ok := parseBasicAuth(basicAuth(user))
		if !ok || username != user.Username() || got != password {
			t.Errorf("%v: the server gets %q and %q, %v", user, username, got, ok)
		}
	}
}
