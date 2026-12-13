package controltransport

import (
	"bufio"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestProxyValidate(t *testing.T) {
	valid := []Proxy{
		{},
		{Type: "http", Host: "proxy.example.com", Port: 8080},
		{Type: "http", Host: "127.0.0.1", Port: 3128, Username: " op ", Password: " sec:ret "},
		{Type: "socks5", Host: "[2001:db8::1]", Port: 1080, Username: "a:b", Password: "p"},
		{Type: "socks5", Host: "::1", Port: 1080, Username: "onlyuser"},
	}
	for _, p := range valid {
		if err := p.Validate(); err != nil {
			t.Fatalf("expected valid proxy %+v, got %v", p, err)
		}
	}

	invalid := []Proxy{
		{Host: "proxy.example.com", Port: 8080},
		{Type: "socks4", Host: "127.0.0.1", Port: 1080},
		{Type: "http", Host: "http://127.0.0.1", Port: 8080},
		{Type: "http", Host: "127.0.0.1:8080", Port: 8080},
		{Type: "http", Host: "proxy.example.com", Port: 0},
		{Type: "socks5", Host: "127.0.0.1", Port: 70000},
		{Type: "socks5", Host: "127.0.0.1", Port: 1080, Password: "secret"},
		{Type: "http", Host: "127.0.0.1", Port: 8080, Username: "bad:user", Password: "secret"},
		{Type: "socks5", Host: "127.0.0.1", Port: 1080, Username: strings.Repeat("a", 256)},
		{Type: "http", Host: "127.0.0.1", Port: 8080, Username: "u", Password: strings.Repeat("b", 256)},
	}
	for _, p := range invalid {
		if err := p.Validate(); err == nil {
			t.Fatalf("expected invalid proxy %+v to fail validation", p)
		}
	}
}

func TestHTTPConnectTunnelAndAuthErrors(t *testing.T) {
	run := func(wantUser, wantPass, sendUser, sendPass string, forceStatus int) error {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()

		go func() {
			c, err := l.Accept()
			if err != nil {
				return
			}
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(2 * time.Second))
			req, err := http.ReadRequest(bufio.NewReader(c))
			if err != nil {
				return
			}
			if forceStatus != 0 {
				_, _ = fmt.Fprintf(c, "HTTP/1.1 %d %s\r\n\r\n", forceStatus, http.StatusText(forceStatus))
				return
			}
			if wantUser != "" {
				expected := "Basic " + base64.StdEncoding.EncodeToString([]byte(wantUser+":"+wantPass))
				if req.Header.Get("Proxy-Authorization") != expected {
					_, _ = io.WriteString(c, "HTTP/1.1 407 Proxy Authentication Required\r\n\r\n")
					return
				}
			}
			_, _ = io.WriteString(c, "HTTP/1.1 200 Connection Established\r\n\r\npong")
			_, _ = io.Copy(io.Discard, c)
		}()

		p := Proxy{Type: "http", Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, Username: sendUser, Password: sendPass}
		conn, err := p.Dial(t.Context(), "node.invalid:62050")
		if err != nil {
			return err
		}
		defer conn.Close()
		buf := make([]byte, 4)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return err
		}
		if string(buf) != "pong" {
			t.Fatalf("got %q, want pong", buf)
		}
		return nil
	}

	if err := run("", "", "", "", 0); err != nil {
		t.Fatalf("unauthenticated HTTP CONNECT failed: %v", err)
	}
	if err := run(" op ", " sec ", " op ", " sec ", 0); err != nil {
		t.Fatalf("authenticated HTTP CONNECT failed: %v", err)
	}
	err := run("op", "sec", "op", "wrong", 0)
	var authErr *ProxyAuthenticationError
	if !errors.As(err, &authErr) || authErr.Type != "HTTP CONNECT" {
		t.Fatalf("expected HTTP CONNECT ProxyAuthenticationError, got %v", err)
	}
	if err := run("", "", "", "", http.StatusForbidden); err == nil || !strings.Contains(err.Error(), "HTTP 403") {
		t.Fatalf("expected HTTP 403 error, got %v", err)
	}
}

func TestSOCKS5TunnelCredentialsAndTargets(t *testing.T) {
	run := func(requireAuth bool, wantUser, wantPass, sendUser, sendPass, targetAddr, expectedTarget string) error {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		if err != nil {
			t.Fatal(err)
		}
		defer l.Close()

		go func() {
			c, err := l.Accept()
			if err != nil {
				return
			}
			defer c.Close()
			_ = c.SetDeadline(time.Now().Add(2 * time.Second))
			r := bufio.NewReader(c)
			ver, err := r.ReadByte()
			if err != nil || ver != 0x05 {
				return
			}
			nMethods, err := r.ReadByte()
			if err != nil {
				return
			}
			methods := make([]byte, nMethods)
			if _, err := io.ReadFull(r, methods); err != nil {
				return
			}
			hasUserPass := false
			for _, m := range methods {
				if m == 0x02 {
					hasUserPass = true
				}
			}
			if requireAuth {
				if !hasUserPass {
					_, _ = c.Write([]byte{0x05, 0xff})
					return
				}
				_, _ = c.Write([]byte{0x05, 0x02})
				hdr := make([]byte, 2)
				if _, err := io.ReadFull(r, hdr); err != nil || hdr[0] != 0x01 {
					return
				}
				u := make([]byte, hdr[1])
				if _, err := io.ReadFull(r, u); err != nil {
					return
				}
				plen, err := r.ReadByte()
				if err != nil {
					return
				}
				pw := make([]byte, plen)
				if _, err := io.ReadFull(r, pw); err != nil {
					return
				}
				if string(u) != wantUser || string(pw) != wantPass {
					_, _ = c.Write([]byte{0x01, 0x01})
					return
				}
				_, _ = c.Write([]byte{0x01, 0x00})
			} else {
				_, _ = c.Write([]byte{0x05, 0x00})
			}

			reqHdr := make([]byte, 4)
			if _, err := io.ReadFull(r, reqHdr); err != nil || reqHdr[0] != 0x05 || reqHdr[1] != 0x01 {
				return
			}
			var gotHost string
			switch reqHdr[3] {
			case 0x01:
				ip := make([]byte, 4)
				_, _ = io.ReadFull(r, ip)
				gotHost = net.IP(ip).String()
			case 0x04:
				ip := make([]byte, 16)
				_, _ = io.ReadFull(r, ip)
				gotHost = net.IP(ip).String()
			case 0x03:
				dlen, _ := r.ReadByte()
				dom := make([]byte, dlen)
				_, _ = io.ReadFull(r, dom)
				gotHost = string(dom)
			}
			portBuf := make([]byte, 2)
			_, _ = io.ReadFull(r, portBuf)
			gotPort := int(portBuf[0])<<8 | int(portBuf[1])
			got := JoinEndpoint(gotHost, gotPort)
			if got != expectedTarget {
				_, _ = c.Write([]byte{0x05, 0x02, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
				return
			}
			_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0x1f, 0x90})
			_, _ = io.WriteString(c, "socks-ok")
		}()

		p := Proxy{Type: "socks5", Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port, Username: sendUser, Password: sendPass}
		conn, err := p.Dial(t.Context(), targetAddr)
		if err != nil {
			return err
		}
		defer conn.Close()
		buf := make([]byte, 8)
		if _, err := io.ReadFull(conn, buf); err != nil {
			return err
		}
		if string(buf) != "socks-ok" {
			t.Fatalf("got %q, want socks-ok", buf)
		}
		return nil
	}

	if err := run(false, "", "", "", "", "node.invalid:62050", "node.invalid:62050"); err != nil {
		t.Fatalf("unauthenticated SOCKS5 domain dial failed: %v", err)
	}
	if err := run(true, " op ", " sec ", " op ", " sec ", "[::1]:62050", "[::1]:62050"); err != nil {
		t.Fatalf("authenticated SOCKS5 IPv6 dial failed: %v", err)
	}
	var authErr *ProxyAuthenticationError
	if err := run(true, "op", "sec", "op", "wrong", "node.invalid:62050", "node.invalid:62050"); !errors.As(err, &authErr) || authErr.Type != "SOCKS5" {
		t.Fatalf("expected SOCKS5 ProxyAuthenticationError on wrong password, got %v", err)
	}
	if err := run(true, "op", "sec", "", "", "node.invalid:62050", "node.invalid:62050"); !errors.As(err, &authErr) || authErr.Type != "SOCKS5" {
		t.Fatalf("expected SOCKS5 ProxyAuthenticationError when auth required, got %v", err)
	}
}

func TestJoinEndpointIPv6(t *testing.T) {
	for _, host := range []string{"::1", "[::1]", "2001:db8::1", "[2001:db8::1]"} {
		address := JoinEndpoint(host, 1080)
		if err := ValidateEndpoint(address); err != nil {
			t.Fatalf("invalid address %q for %q: %v", address, host, err)
		}
	}
	for _, host := range []string{"[example.com]", "[127.0.0.1]", "[[::1]]"} {
		if err := ValidateEndpoint(JoinEndpoint(host, 1080)); err == nil {
			t.Fatalf("accepted malformed host %q", host)
		}
	}
}

func TestSOCKS5CanceledDuringHandshake(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	finished := make(chan error, 1)
	go func() {
		p := Proxy{Type: "socks5", Host: "127.0.0.1", Port: l.Addr().(*net.TCPAddr).Port}
		conn, err := p.Dial(ctx, "node.invalid:443")
		if conn != nil {
			_ = conn.Close()
		}
		finished <- err
	}()
	_ = l.(*net.TCPListener).SetDeadline(time.Now().Add(5 * time.Second))
	conn, err := l.Accept()
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(5 * time.Second))
	var greeting [3]byte
	if _, err := io.ReadFull(conn, greeting[:]); err != nil {
		t.Fatal(err)
	}
	cancel()
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("expected cancellation during SOCKS5 handshake, got %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("canceled SOCKS5 dial still waiting for the proxy")
	}
}
