// scanner — веб-анализатор хостинг-сервера.
// По домену находит A- и MX-адреса, whois и ответы серверов
// на стандартных портах HTTP, HTTPS, FTP, SSH и SMTP.
package main

import (
	"bufio"
	"crypto/tls"
	_ "embed"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"
)

//go:embed index.html
var indexHTML []byte

const timeout = 5 * time.Second

type MX struct {
	Host string   `json:"host"`
	Pref uint16   `json:"pref"`
	IPs  []string `json:"ips"`
}

type Probe struct {
	Proto   string `json:"proto"`
	Host    string `json:"host"`
	IP      string `json:"ip"`
	Port    int    `json:"port"`
	Open    bool   `json:"open"`
	Summary string `json:"summary"`
	Full    string `json:"full"`
}

type Report struct {
	Domain string   `json:"domain"`
	Whois  string   `json:"whois"`
	A      []string `json:"a"`
	MX     []MX     `json:"mx"`
	Probes []Probe  `json:"probes"`
}

// ipv4 возвращает A-записи имени.
func ipv4(name string) []string {
	ips, err := net.LookupIP(name)
	if err != nil {
		return nil
	}
	var out []string
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			out = append(out, v4.String())
		}
	}
	return out
}

// whoisQuery отправляет запрос whois-серверу по TCP:43 и возвращает ответ.
func whoisQuery(server, query string) (string, error) {
	c, err := net.DialTimeout("tcp", server+":43", timeout)
	if err != nil {
		return "", err
	}
	defer c.Close()
	c.SetDeadline(time.Now().Add(2 * timeout))
	fmt.Fprintf(c, "%s\r\n", query)
	b, err := io.ReadAll(c)
	return string(b), err
}

// whois спрашивает у IANA whois-сервер зоны и запрашивает домен у него.
func whois(domain string) string {
	iana, err := whoisQuery("whois.iana.org", domain)
	if err != nil {
		return "whois.iana.org: " + err.Error()
	}
	for _, line := range strings.Split(iana, "\n") {
		if strings.HasPrefix(line, "refer:") {
			server := strings.TrimSpace(strings.TrimPrefix(line, "refer:"))
			ans, err := whoisQuery(server, domain)
			if err != nil {
				return server + ": " + err.Error()
			}
			return "whois-сервер: " + server + "\n\n" + ans
		}
	}
	return iana
}

// readReply читает ответ SMTP/FTP: строки вида "220-..." до строки "220 ...".
func readReply(r *bufio.Reader) (string, error) {
	var sb strings.Builder
	for {
		line, err := r.ReadString('\n')
		sb.WriteString(line)
		if err != nil {
			return sb.String(), err
		}
		if len(line) < 4 || line[3] != '-' {
			return sb.String(), nil
		}
	}
}

func firstLine(s string) string {
	return strings.TrimSpace(strings.SplitN(s, "\n", 2)[0])
}

// probeHTTP отправляет GET / на ip:port с заголовком Host и читает заголовки ответа.
func probeHTTP(p *Probe, domain string) {
	addr := net.JoinHostPort(p.IP, fmt.Sprint(p.Port))
	var c net.Conn
	var err error
	d := &net.Dialer{Timeout: timeout}
	if p.Port == 443 {
		c, err = tls.DialWithDialer(d, "tcp", addr, &tls.Config{ServerName: domain, InsecureSkipVerify: true})
	} else {
		c, err = d.Dial("tcp", addr)
	}
	if err != nil {
		p.Summary = err.Error()
		return
	}
	defer c.Close()
	p.Open = true
	c.SetDeadline(time.Now().Add(timeout))
	// User-Agent как у curl: WAF некоторых сайтов (bmstu.ru) молча рвёт соединение с незнакомым UA.
	fmt.Fprintf(c, "GET / HTTP/1.1\r\nHost: %s\r\nUser-Agent: curl/8.5.0\r\nAccept: */*\r\nConnection: close\r\n\r\n", domain)
	r := bufio.NewReader(c)
	var sb strings.Builder
	for {
		line, err := r.ReadString('\n')
		sb.WriteString(line)
		if err != nil || line == "\r\n" || line == "\n" {
			break
		}
	}
	p.Full = sb.String()
	p.Summary = firstLine(p.Full)
}

// probeBanner читает приветствие FTP/SSH/SMTP; для SMTP ещё отправляет EHLO.
func probeBanner(p *Probe) {
	c, err := net.DialTimeout("tcp", net.JoinHostPort(p.IP, fmt.Sprint(p.Port)), timeout)
	if err != nil {
		p.Summary = err.Error()
		return
	}
	defer c.Close()
	p.Open = true
	c.SetDeadline(time.Now().Add(timeout))
	r := bufio.NewReader(c)
	var sb strings.Builder
	var banner string
	if p.Proto == "SSH" {
		banner, _ = r.ReadString('\n') // SSH-2.0-... — одна строка
	} else {
		banner, _ = readReply(r)
	}
	p.Summary = firstLine(banner)
	if p.Summary == "" {
		p.Summary = "порт открыт, сервер ничего не прислал"
		return
	}
	sb.WriteString(banner)
	switch p.Proto {
	case "FTP":
		fmt.Fprint(c, "QUIT\r\n")
		sb.WriteString("> QUIT\n")
		reply, _ := readReply(r)
		sb.WriteString(reply)
	case "SMTP":
		fmt.Fprint(c, "EHLO scanner\r\n")
		sb.WriteString("> EHLO scanner\n")
		reply, _ := readReply(r)
		sb.WriteString(reply)
		fmt.Fprint(c, "QUIT\r\n")
		sb.WriteString("> QUIT\n")
		reply, _ = readReply(r)
		sb.WriteString(reply)
	}
	p.Full = sb.String()
}

func scan(domain string) Report {
	rep := Report{Domain: domain, A: ipv4(domain)}
	var wg sync.WaitGroup

	wg.Add(1)
	go func() { defer wg.Done(); rep.Whois = whois(domain) }()

	mxs, _ := net.LookupMX(domain)
	sort.Slice(mxs, func(i, j int) bool { return mxs[i].Pref < mxs[j].Pref })
	for _, m := range mxs {
		host := strings.TrimSuffix(m.Host, ".")
		rep.MX = append(rep.MX, MX{Host: host, Pref: m.Pref, IPs: ipv4(host)})
	}

	for _, ip := range rep.A {
		rep.Probes = append(rep.Probes,
			Probe{Proto: "HTTP", Host: domain, IP: ip, Port: 80},
			Probe{Proto: "HTTP", Host: domain, IP: ip, Port: 443},
			Probe{Proto: "FTP", Host: domain, IP: ip, Port: 21},
			Probe{Proto: "SSH", Host: domain, IP: ip, Port: 22},
		)
	}
	for _, m := range rep.MX {
		for _, ip := range m.IPs {
			rep.Probes = append(rep.Probes, Probe{Proto: "SMTP", Host: m.Host, IP: ip, Port: 25})
		}
	}

	for i := range rep.Probes {
		wg.Add(1)
		go func(p *Probe) {
			defer wg.Done()
			if p.Proto == "HTTP" {
				probeHTTP(p, domain)
			} else {
				probeBanner(p)
			}
		}(&rep.Probes[i])
	}
	wg.Wait()
	return rep
}

func main() {
	addr := flag.String("addr", ":8085", "адрес веб-сервера")
	flag.Parse()

	http.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(indexHTML)
	})
	http.HandleFunc("/scan", func(w http.ResponseWriter, r *http.Request) {
		domain := strings.TrimSpace(strings.ToLower(r.URL.Query().Get("domain")))
		if domain == "" {
			http.Error(w, "нужен домен", http.StatusBadRequest)
			return
		}
		log.Printf("%s: scan %s", r.RemoteAddr, domain)
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(scan(domain))
	})
	log.Printf("слушаю %s", *addr)
	log.Fatal(http.ListenAndServe(*addr, nil))
}
