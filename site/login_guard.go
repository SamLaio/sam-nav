package main

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"log"
	"math/big"
	noise "math/rand/v2"
	"net"
	"sync"
	"time"
)

type challenge struct {
	ip, code string
	expires  time.Time
}

type loginGuard struct {
	mu       sync.Mutex
	codes    map[string]challenge
	failures map[string]int
	syslog   string
}

func newLoginGuard(addr string) loginGuard {
	return loginGuard{codes: make(map[string]challenge), failures: make(map[string]int), syslog: addr}
}

func (g *loginGuard) issue(ip string) (string, string) {
	id := rand.Text()
	n, err := rand.Int(rand.Reader, big.NewInt(100000))
	if err != nil {
		panic(err)
	}
	code := fmt.Sprintf("%05d", n)
	g.mu.Lock()
	defer g.mu.Unlock()
	now := time.Now()
	for key, item := range g.codes {
		if !now.Before(item.expires) {
			delete(g.codes, key)
		}
	}
	if len(g.codes) >= 4096 {
		for key := range g.codes {
			delete(g.codes, key)
			break
		}
	}
	g.codes[id] = challenge{ip, code, now.Add(5 * time.Minute)}
	return id, code
}

func (g *loginGuard) consume(ip, id, code string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	item, ok := g.codes[id]
	delete(g.codes, id)
	return ok && item.ip == ip && time.Now().Before(item.expires) && item.code == code
}

func (g *loginGuard) record(ip string, success bool) {
	if g.syslog == "" || net.ParseIP(ip) == nil {
		return
	}
	g.mu.Lock()
	if success {
		delete(g.failures, ip)
		g.mu.Unlock()
		return
	}
	if len(g.failures) >= 8192 && g.failures[ip] == 0 {
		for key := range g.failures {
			delete(g.failures, key)
			break
		}
	}
	g.failures[ip]++
	if g.failures[ip] < 3 {
		g.mu.Unlock()
		return
	}
	delete(g.failures, ip)
	g.mu.Unlock()

	conn, err := net.DialTimeout("udp", g.syslog, time.Second)
	if err == nil {
		defer conn.Close()
		if err = conn.SetWriteDeadline(time.Now().Add(time.Second)); err == nil {
			_, err = fmt.Fprintf(conn, "<36>%s sam-nav auth: admin login failed 3 times src_ip=%s", time.Now().Format(time.Stamp), ip)
		}
	}
	if err != nil {
		log.Printf("傳送登入失敗日誌至 NAS 失敗：%v", err)
	}
}

// 每列以五個位元表示字形，僅將繪製後的 PNG 傳給瀏覽器。
var digitRows = [10][7]int{
	{14, 17, 17, 17, 17, 17, 14},
	{4, 12, 4, 4, 4, 4, 14},
	{14, 17, 1, 2, 4, 8, 31},
	{30, 1, 1, 14, 1, 1, 30},
	{2, 6, 10, 18, 31, 2, 2},
	{31, 16, 16, 30, 1, 1, 30},
	{14, 16, 16, 30, 17, 17, 14},
	{31, 1, 2, 4, 8, 8, 8},
	{14, 17, 17, 14, 17, 17, 14},
	{14, 17, 17, 15, 1, 1, 14},
}

func captchaImage(code string) string {
	img := image.NewRGBA(image.Rect(0, 0, 150, 52))
	draw.Draw(img, img.Bounds(), image.NewUniform(color.RGBA{235, 244, 255, 255}), image.Point{}, draw.Src)
	for i, digit := range code {
		top, tilt := 6+noise.IntN(12), noise.IntN(3)-1
		ink := image.NewUniform(color.RGBA{24, uint8(40 + noise.IntN(50)), 110, 255})
		for row, bits := range digitRows[digit-'0'] {
			for col := range 5 {
				if bits&(16>>col) != 0 {
					x, y := 7+i*29+col*4+tilt*(row-3), top+row*4
					draw.Draw(img, image.Rect(x, y, x+5, y+5), ink, image.Point{}, draw.Src)
				}
			}
		}
	}
	for range 400 {
		img.SetRGBA(noise.IntN(150), noise.IntN(52), color.RGBA{105, 134, 169, 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		panic(err)
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(buf.Bytes())
}
