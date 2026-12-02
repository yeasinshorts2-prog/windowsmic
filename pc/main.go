package main

import (
	"bufio"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha1"
	"crypto/subtle"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	_ "embed"
	"encoding/base64"
	"encoding/binary"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

//go:embed phone.html
var page []byte

const port = "8443"

var (
	pin    string
	device int
	mu     sync.Mutex
	fails  = map[string]int{}
	busy   bool
)

func main() {
	in := bufio.NewReader(os.Stdin)
	fail := func(err error) {
		fmt.Println("ERROR:", err)
		fmt.Println("Press Enter to close.")
		in.ReadString('\n')
		os.Exit(1)
	}
	fmt.Println("=== PhoneMic (PC) ===")
	devs := outputDevices()
	if len(devs) == 0 {
		fail(errors.New("no audio output device found"))
	}
	def := 0
	for i, d := range devs {
		fmt.Printf("  %d) %s\n", i, d)
		if strings.Contains(strings.ToUpper(d), "CABLE INPUT") {
			def = i
		}
	}
	fmt.Printf("Select output device number [Enter = %d]: ", def)
	line, _ := in.ReadString('\n')
	device = def
	if n, err := strconv.Atoi(strings.TrimSpace(line)); err == nil && n >= 0 && n < len(devs) {
		device = n
	}
	fmt.Println("Using:", devs[device])

	n, err := rand.Int(rand.Reader, big.NewInt(900000))
	if err != nil {
		fail(err)
	}
	pin = fmt.Sprint(n.Int64() + 100000)

	cert, err := loadCert()
	if err != nil {
		fail(err)
	}
	ln, err := net.Listen("tcp4", ":"+port)
	if err != nil {
		fail(err)
	}
	fmt.Println("\nOpen one of these in the phone browser (same WiFi):")
	for _, ip := range localIPs() {
		fmt.Printf("    https://%s:%s\n", ip, port)
	}
	fmt.Println("\nPIN:", pin)
	fmt.Println("Keep this window open. Close it to stop.")

	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		w.Write(page)
	})
	mux.HandleFunc("/ws", serveWS)
	srv := &http.Server{
		Handler:           mux,
		TLSConfig:         &tls.Config{Certificates: []tls.Certificate{cert}},
		ReadHeaderTimeout: 10 * time.Second,
		ErrorLog:          log.New(io.Discard, "", 0),
	}
	fail(srv.ServeTLS(ln, "", ""))
}

func localIPs() (out []string) {
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if n, ok := a.(*net.IPNet); ok && n.IP.To4() != nil && n.IP.IsPrivate() {
			out = append(out, n.IP.String())
		}
	}
	if len(out) == 0 {
		out = []string{"(no network found - connect to WiFi and restart)"}
	}
	return
}

// loadCert reuses a saved self-signed certificate so the phone warns only once.
func loadCert() (tls.Certificate, error) {
	dir, err := os.UserConfigDir()
	if err != nil {
		return tls.Certificate{}, err
	}
	dir = filepath.Join(dir, "PhoneMic")
	cf, kf := filepath.Join(dir, "cert.pem"), filepath.Join(dir, "key.pem")
	if c, err := tls.LoadX509KeyPair(cf, kf); err == nil {
		return c, nil
	}
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		return tls.Certificate{}, err
	}
	t := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "PhoneMic"},
		NotBefore:    time.Now().Add(-24 * time.Hour),
		NotAfter:     time.Now().AddDate(1, 0, 0),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{"phonemic.local"},
	}
	for _, s := range localIPs() {
		if ip := net.ParseIP(s); ip != nil {
			t.IPAddresses = append(t.IPAddresses, ip)
		}
	}
	der, err := x509.CreateCertificate(rand.Reader, t, t, &key.PublicKey, key)
	if err != nil {
		return tls.Certificate{}, err
	}
	kb, err := x509.MarshalECPrivateKey(key)
	if err != nil {
		return tls.Certificate{}, err
	}
	cp := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	kp := pem.EncodeToMemory(&pem.Block{Type: "EC PRIVATE KEY", Bytes: kb})
	if os.MkdirAll(dir, 0700) == nil {
		os.WriteFile(cf, cp, 0600)
		os.WriteFile(kf, kp, 0600)
	}
	return tls.X509KeyPair(cp, kp)
}

func serveWS(w http.ResponseWriter, r *http.Request) {
	if o, err := url.Parse(r.Header.Get("Origin")); err != nil || o.Host != r.Host {
		http.Error(w, "bad origin", 403)
		return
	}
	key := r.Header.Get("Sec-WebSocket-Key")
	if key == "" {
		http.Error(w, "websocket only", 400)
		return
	}
	hj, ok := w.(http.Hijacker)
	if !ok {
		http.Error(w, "unsupported", 500)
		return
	}
	conn, rw, err := hj.Hijack()
	if err != nil {
		return
	}
	defer conn.Close()
	h := sha1.Sum([]byte(key + "258EAFA5-E914-47DA-95CA-C5AB0DC85B11"))
	fmt.Fprintf(rw, "HTTP/1.1 101 Switching Protocols\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Accept: %s\r\n\r\n", base64.StdEncoding.EncodeToString(h[:]))
	if rw.Flush() != nil {
		return
	}
	conn.SetDeadline(time.Now().Add(10 * time.Second))

	// first message: "PIN SAMPLERATE"
	op, msg, err := readFrame(rw.Reader)
	if err != nil || op != 1 {
		return
	}
	f := strings.Fields(string(msg))
	if len(f) != 2 {
		return
	}
	ip, _, _ := net.SplitHostPort(conn.RemoteAddr().String())
	mu.Lock()
	reply := "OK"
	if fails[ip] >= 5 {
		reply = "LOCKED"
	} else if subtle.ConstantTimeCompare([]byte(f[0]), []byte(pin)) != 1 {
		fails[ip]++
		reply = "BADPIN"
	} else if busy {
		reply = "BUSY"
	} else {
		busy = true
		delete(fails, ip)
	}
	mu.Unlock()
	if reply != "OK" {
		writeText(conn, reply)
		return
	}
	defer func() { mu.Lock(); busy = false; mu.Unlock() }()
	rate, err := strconv.Atoi(f[1])
	if err != nil || rate < 8000 || rate > 192000 {
		return
	}
	p, err := openPlayer(device, rate)
	if err != nil {
		fmt.Println("Audio error:", err)
		writeText(conn, "AUDIOERR")
		return
	}
	defer p.Close()
	if writeText(conn, "OK") != nil {
		return
	}
	fmt.Printf("Phone connected: %s (%d Hz)\n", ip, rate)
	defer fmt.Println("Phone disconnected.")
	for {
		conn.SetDeadline(time.Now().Add(10 * time.Second))
		op, data, err := readFrame(rw.Reader)
		if err != nil || op == 8 {
			return
		}
		if op == 2 {
			p.Write(data)
		}
	}
}

// readFrame reads one unfragmented client frame (all that browsers send for small messages).
func readFrame(r io.Reader) (byte, []byte, error) {
	var h [2]byte
	if _, err := io.ReadFull(r, h[:]); err != nil {
		return 0, nil, err
	}
	if h[0]&0x80 == 0 || h[1]&0x80 == 0 {
		return 0, nil, errors.New("unsupported frame")
	}
	n := uint64(h[1] & 0x7f)
	if n == 126 {
		var b [2]byte
		if _, err := io.ReadFull(r, b[:]); err != nil {
			return 0, nil, err
		}
		n = uint64(binary.BigEndian.Uint16(b[:]))
	} else if n == 127 {
		return 0, nil, errors.New("frame too large")
	}
	var m [4]byte
	if _, err := io.ReadFull(r, m[:]); err != nil {
		return 0, nil, err
	}
	d := make([]byte, n)
	if _, err := io.ReadFull(r, d); err != nil {
		return 0, nil, err
	}
	for i := range d {
		d[i] ^= m[i%4]
	}
	return h[0] & 0x0f, d, nil
}

func writeText(w io.Writer, s string) error {
	_, err := w.Write(append([]byte{0x81, byte(len(s))}, s...))
	return err
}
