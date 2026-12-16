package main

import (
	"net"
	"strconv"
	"testing"
	"time"
)

func TestListenNetwork(t *testing.T) {
	for _, tc := range []struct {
		args []string
		want string
	}{
		{nil, "tcp"},
		{[]string{"serve-fnos"}, "tcp4"},
		{[]string{"init-admin", "/data"}, "tcp"},
		{[]string{"serve-fnos", "extra"}, "tcp"},
	} {
		if got := listenNetwork(isFnosLaunch(tc.args)); got != tc.want {
			t.Fatalf("%q: got %q, want %q", tc.args, got, tc.want)
		}
	}
}

func TestIPv4OnlyListener(t *testing.T) {
	network := listenNetwork(isFnosLaunch([]string{"serve-fnos"}))
	l, err := net.Listen(network, ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	addr := l.Addr().(*net.TCPAddr)
	if addr.IP.To4() == nil {
		t.Fatalf("not an IPv4 listener: %v", addr)
	}
	port := strconv.Itoa(addr.Port)
	conn, err := net.DialTimeout("tcp4", net.JoinHostPort("127.0.0.1", port), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
	conn, err = net.DialTimeout("tcp6", net.JoinHostPort("::1", port), time.Second)
	if err == nil {
		conn.Close()
		t.Fatal("IPv6 unexpectedly reachable")
	}
}
