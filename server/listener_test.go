package main

import (
	"net"
	"strconv"
	"testing"
	"time"
)

func TestListenNetwork(t *testing.T) {
	for input, want := range map[string]string{"": "tcp", "tcp": "tcp", "tcp4": "tcp4", "tcp6": "tcp6"} {
		got, err := listenNetwork(input)
		if err != nil || got != want {
			t.Fatalf("%q: got %q, %v", input, got, err)
		}
	}
	if _, err := listenNetwork("invalid"); err == nil {
		t.Fatal("invalid listener must fail closed")
	}
}

func TestIPv4OnlyListener(t *testing.T) {
	network, err := listenNetwork("tcp4")
	if err != nil {
		t.Fatal(err)
	}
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
