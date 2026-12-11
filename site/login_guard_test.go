package main

import (
	"net"
	"strings"
	"testing"
	"time"
)

func TestCaptchaSingleUse(t *testing.T) {
	g := newLoginGuard("")
	ip := "192.0.2.1"
	id, code := g.issue(ip)
	if g.consume(ip, id, "wrong") || g.consume(ip, id, code) {
		t.Fatal("錯誤答案應使驗證碼失效")
	}
	id, code = g.issue(ip)
	if !g.consume(ip, id, code) || g.consume(ip, id, code) {
		t.Fatal("驗證碼只能成功使用一次")
	}
	id, code = g.issue(ip)
	if g.consume("192.0.2.2", id, code) {
		t.Fatal("不同來源不能使用同一驗證碼")
	}
	id, code = g.issue(ip)
	g.codes[id] = challenge{ip, code, time.Now().Add(-time.Second)}
	if g.consume(ip, id, code) {
		t.Fatal("過期驗證碼應失效")
	}
}

func TestLoginFailureSyslog(t *testing.T) {
	listener, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	g := newLoginGuard(listener.LocalAddr().String())
	ip := "192.0.2.1"
	g.record(ip, false)
	g.record(ip, true)
	g.record("192.0.2.2", false)
	g.record(ip, false)
	g.record(ip, false)
	if g.failures[ip] != 2 {
		t.Fatal("登入成功應歸零，各 IP 應分開累計")
	}
	g.record(ip, false)
	if err := listener.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	buf := make([]byte, 512)
	n, _, err := listener.ReadFrom(buf)
	if err != nil || !strings.Contains(string(buf[:n]), "src_ip="+ip) || g.failures[ip] != 0 {
		t.Fatalf("第三次失敗應通知並歸零，收到 %q，錯誤 %v", buf[:n], err)
	}
}
