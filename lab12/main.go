package main

import (
	"bufio"
	"bytes"
	"crypto/rand"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"flag"
	"fmt"
	"html/template"
	"io"
	"log"
	"mime"
	"mime/multipart"
	"net"
	"net/http"
	"net/smtp"
	"net/textproto"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

const imageCID = "bibbob@lab12"

type inlineImage struct {
	ContentType string
	Filename    string
	Data        []byte
}

type config struct {
	Host      string
	Port      int
	User      string
	Password  string
	From      string
	FromName  string
	To        []string
	Subject   string
	Name      string
	ImagePath string
}

type message struct {
	From     string
	FromName string
	To       []string
	Subject  string
	Text     string
	HTML     string
	Date     time.Time
	Image    *inlineImage
}

type pageData struct {
	Greeting string
	Date     string
	ImageCID string
	HasImage bool
}

func main() {
	preview := flag.Bool("preview", false, "сохранить preview.html вместо отправки")
	flag.Parse()
	if err := run(*preview); err != nil {
		log.Fatal(err)
	}
}

func run(preview bool) error {
	if err := loadDotEnv(".env"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("чтение .env: %w", err)
	}

	cfg, err := loadConfig(os.Getenv)
	if err != nil {
		return err
	}

	now := time.Now()
	image, err := loadImage(cfg.ImagePath)
	if err != nil {
		return err
	}
	html, err := renderPage(cfg.Name, now, imageCID)
	if err != nil {
		return err
	}

	if preview {
		if err := os.WriteFile("preview.html", []byte(previewDocument(html, image)), 0o644); err != nil {
			return fmt.Errorf("сохранение preview.html: %w", err)
		}
		fmt.Println("HTML-письмо сохранено в preview.html")
		return nil
	}

	if err := cfg.validate(); err != nil {
		return err
	}

	payload, err := buildMessage(message{
		From:     cfg.From,
		FromName: cfg.FromName,
		To:       cfg.To,
		Subject:  cfg.Subject,
		Text:     renderText(cfg.Name, now),
		HTML:     html,
		Date:     now,
		Image:    &image,
	})
	if err != nil {
		return err
	}

	if err := sendMail(cfg, payload); err != nil {
		return fmt.Errorf("отправка письма: %w", err)
	}

	fmt.Printf("Письмо отправлено: %s → %s\n", cfg.From, strings.Join(cfg.To, ", "))
	return nil
}

func loadDotEnv(path string) error {
	file, err := os.Open(path)
	if err != nil {
		return err
	}
	defer file.Close()

	scanner := bufio.NewScanner(file)
	lineNumber := 0
	for scanner.Scan() {
		lineNumber++
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}

		key, value, found := strings.Cut(line, "=")
		if !found {
			return fmt.Errorf("%s:%d: ожидается формат KEY=VALUE", path, lineNumber)
		}
		key = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(key), "export "))
		value = strings.TrimSpace(value)
		if len(value) >= 2 && ((value[0] == '"' && value[len(value)-1] == '"') || (value[0] == '\'' && value[len(value)-1] == '\'')) {
			value = value[1 : len(value)-1]
		}
		if key == "" {
			return fmt.Errorf("%s:%d: пустое имя переменной", path, lineNumber)
		}
		if _, exists := os.LookupEnv(key); exists {
			continue
		}
		if err := os.Setenv(key, value); err != nil {
			return err
		}
	}
	return scanner.Err()
}

func loadConfig(getenv func(string) string) (config, error) {
	cfg := config{
		Host:      getenvOr(getenv, "SMTP_HOST", "smtp.yandex.ru"),
		User:      strings.TrimSpace(getenv("SMTP_USER")),
		Password:  getenvFirst(getenv, "SMTP_PASSWORD", "password"),
		FromName:  getenvOr(getenv, "MAIL_FROM_NAME", "Go SMTP"),
		Subject:   getenvOr(getenv, "MAIL_SUBJECT", "Лаба по SMTP Булдаков А С ИУ9-32Б"),
		Name:      strings.TrimSpace(getenv("MAIL_NAME")),
		ImagePath: getenvOr(getenv, "MAIL_IMAGE", "bibbob.jpg"),
	}

	rawPort := getenvOr(getenv, "SMTP_PORT", "465")
	port, err := strconv.Atoi(rawPort)
	if err != nil || port < 1 || port > 65535 {
		return config{}, fmt.Errorf("SMTP_PORT должен быть числом от 1 до 65535, получено %q", rawPort)
	}
	cfg.Port = port

	cfg.From = strings.TrimSpace(getenv("MAIL_FROM"))
	if cfg.From == "" {
		cfg.From = cfg.User
	}

	cfg.To = splitRecipients(getenv("MAIL_TO"))
	if len(cfg.To) == 0 {
		cfg.To = []string{"danila@posevin.com"}
	}

	return cfg, nil
}

func (c config) validate() error {
	if c.User == "" {
		return errors.New("SMTP_USER не задан: добавь в .env строку SMTP_USER=твой-логин@yandex.ru")
	}
	if c.Password == "" {
		return errors.New("SMTP_PASSWORD не задан: добавь в .env пароль приложения Яндекса")
	}
	return nil
}

func getenvOr(getenv func(string) string, key, fallback string) string {
	if value := strings.TrimSpace(getenv(key)); value != "" {
		return value
	}
	return fallback
}

func getenvFirst(getenv func(string) string, keys ...string) string {
	for _, key := range keys {
		if value := strings.TrimSpace(getenv(key)); value != "" {
			return value
		}
	}
	return ""
}

func splitRecipients(raw string) []string {
	var recipients []string
	for _, part := range strings.Split(raw, ",") {
		if trimmed := strings.TrimSpace(part); trimmed != "" {
			recipients = append(recipients, trimmed)
		}
	}
	return recipients
}

func renderPage(name string, date time.Time, cid string) (string, error) {
	raw, err := os.ReadFile("template.html")
	if err != nil {
		return "", fmt.Errorf("чтение template.html: %w", err)
	}
	tmpl, err := template.New("letter").Parse(string(raw))
	if err != nil {
		return "", fmt.Errorf("разбор template.html: %w", err)
	}

	var rendered bytes.Buffer
	if err := tmpl.Execute(&rendered, pageData{
		Greeting: greetingFor(name),
		Date:     date.Format("02.01.2006"),
		ImageCID: cid,
		HasImage: cid != "",
	}); err != nil {
		return "", fmt.Errorf("рендер HTML-письма: %w", err)
	}
	return rendered.String(), nil
}

func renderText(name string, date time.Time) string {
	return fmt.Sprintf(
		"%s\r\n\r\nЭто письмо отправлено через SMTP Яндекса из Go.\r\n\r\nХорошего дня и зелёного света на всех маршрутах.\r\n\r\nОтправлено из Go · %s\r\n",
		greetingFor(name),
		date.Format("02.01.2006"),
	)
}

func greetingFor(name string) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return "Привет!"
	}
	return "Привет, " + name + "!"
}

func loadImage(path string) (inlineImage, error) {
	expanded := path
	if strings.HasPrefix(expanded, "~/") {
		home, err := os.UserHomeDir()
		if err != nil {
			return inlineImage{}, fmt.Errorf("домашняя директория: %w", err)
		}
		expanded = filepath.Join(home, expanded[2:])
	}

	data, err := os.ReadFile(expanded)
	if err != nil {
		return inlineImage{}, fmt.Errorf("чтение изображения %s: %w", expanded, err)
	}
	contentType := http.DetectContentType(data)
	if !strings.HasPrefix(contentType, "image/") {
		return inlineImage{}, fmt.Errorf("файл %s не похож на изображение (%s)", expanded, contentType)
	}

	return inlineImage{
		ContentType: contentType,
		Filename:    filepath.Base(expanded),
		Data:        data,
	}, nil
}

func previewDocument(html string, img inlineImage) string {
	dataURI := "data:" + img.ContentType + ";base64," + base64.StdEncoding.EncodeToString(img.Data)
	return strings.ReplaceAll(html, "cid:"+imageCID, dataURI)
}

func buildMessage(m message) ([]byte, error) {
	alternativeBoundary, err := randomBoundary()
	if err != nil {
		return nil, err
	}

	var body bytes.Buffer
	contentType := fmt.Sprintf(`multipart/alternative; boundary=%q`, alternativeBoundary)

	if m.Image == nil {
		if err := writeAlternative(&body, alternativeBoundary, m); err != nil {
			return nil, err
		}
	} else {
		relatedBoundary, err := randomBoundary()
		if err != nil {
			return nil, err
		}
		contentType = fmt.Sprintf(`multipart/related; boundary=%q; type="multipart/alternative"`, relatedBoundary)

		related := multipart.NewWriter(&body)
		if err := related.SetBoundary(relatedBoundary); err != nil {
			return nil, fmt.Errorf("boundary вложения: %w", err)
		}

		alternativeHeader := make(textproto.MIMEHeader)
		alternativeHeader.Set("Content-Type", fmt.Sprintf(`multipart/alternative; boundary=%q`, alternativeBoundary))
		alternativePart, err := related.CreatePart(alternativeHeader)
		if err != nil {
			return nil, fmt.Errorf("часть multipart/alternative: %w", err)
		}
		var alternative bytes.Buffer
		if err := writeAlternative(&alternative, alternativeBoundary, m); err != nil {
			return nil, err
		}
		if _, err := alternativePart.Write(alternative.Bytes()); err != nil {
			return nil, fmt.Errorf("запись multipart/alternative: %w", err)
		}

		imageHeader := make(textproto.MIMEHeader)
		imageHeader.Set("Content-Type", fmt.Sprintf(`%s; name=%q`, m.Image.ContentType, m.Image.Filename))
		imageHeader.Set("Content-Transfer-Encoding", "base64")
		imageHeader.Set("Content-ID", "<"+imageCID+">")
		imageHeader.Set("Content-Disposition", fmt.Sprintf(`inline; filename=%q`, m.Image.Filename))
		imagePart, err := related.CreatePart(imageHeader)
		if err != nil {
			return nil, fmt.Errorf("часть изображения: %w", err)
		}
		if _, err := io.WriteString(imagePart, wrapBase64(m.Image.Data)); err != nil {
			return nil, fmt.Errorf("запись изображения: %w", err)
		}
		if err := related.Close(); err != nil {
			return nil, fmt.Errorf("закрытие multipart/related: %w", err)
		}
	}

	messageID, err := makeMessageID(m.From, m.Date)
	if err != nil {
		return nil, err
	}

	var result bytes.Buffer
	writeHeader := func(name, value string) {
		fmt.Fprintf(&result, "%s: %s\r\n", name, value)
	}
	writeHeader("From", formatAddress(m.FromName, m.From))
	writeHeader("To", strings.Join(m.To, ", "))
	writeHeader("Subject", mime.BEncoding.Encode("UTF-8", m.Subject))
	writeHeader("Date", m.Date.Format(time.RFC1123Z))
	writeHeader("Message-ID", messageID)
	writeHeader("MIME-Version", "1.0")
	writeHeader("Content-Type", contentType)
	result.WriteString("\r\n")
	result.Write(body.Bytes())
	return result.Bytes(), nil
}

func writeAlternative(w io.Writer, boundary string, m message) error {
	writer := multipart.NewWriter(w)
	if err := writer.SetBoundary(boundary); err != nil {
		return fmt.Errorf("boundary письма: %w", err)
	}

	for _, part := range []struct {
		contentType string
		content     string
	}{
		{`text/plain; charset="UTF-8"`, m.Text},
		{`text/html; charset="UTF-8"`, m.HTML},
	} {
		header := make(textproto.MIMEHeader)
		header.Set("Content-Type", part.contentType)
		header.Set("Content-Transfer-Encoding", "base64")
		writerPart, err := writer.CreatePart(header)
		if err != nil {
			return fmt.Errorf("часть %s: %w", part.contentType, err)
		}
		if _, err := io.WriteString(writerPart, wrapBase64([]byte(part.content))); err != nil {
			return fmt.Errorf("запись %s: %w", part.contentType, err)
		}
	}

	if err := writer.Close(); err != nil {
		return fmt.Errorf("закрытие multipart/alternative: %w", err)
	}
	return nil
}

func randomBoundary() (string, error) {
	raw := make([]byte, 16)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("генерация boundary: %w", err)
	}
	return "go-mail-" + hex.EncodeToString(raw), nil
}

func makeMessageID(from string, date time.Time) (string, error) {
	domain := "localhost"
	if at := strings.LastIndex(from, "@"); at >= 0 && at < len(from)-1 {
		domain = from[at+1:]
	}
	raw := make([]byte, 8)
	if _, err := rand.Read(raw); err != nil {
		return "", fmt.Errorf("генерация Message-ID: %w", err)
	}
	return fmt.Sprintf("<%d.%s@%s>", date.UnixNano(), hex.EncodeToString(raw), domain), nil
}

func formatAddress(name, address string) string {
	if name == "" {
		return address
	}
	return mime.BEncoding.Encode("UTF-8", name) + " <" + address + ">"
}

func wrapBase64(data []byte) string {
	encoded := base64.StdEncoding.EncodeToString(data)
	var wrapped strings.Builder
	for len(encoded) > 76 {
		wrapped.WriteString(encoded[:76])
		wrapped.WriteString("\r\n")
		encoded = encoded[76:]
	}
	wrapped.WriteString(encoded)
	return wrapped.String()
}

func sendMail(cfg config, payload []byte) error {
	address := net.JoinHostPort(cfg.Host, strconv.Itoa(cfg.Port))
	tlsConfig := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}
	dialer := &net.Dialer{Timeout: 15 * time.Second}

	var conn net.Conn
	var err error
	if cfg.Port == 465 {
		conn, err = tls.DialWithDialer(dialer, "tcp", address, tlsConfig)
	} else {
		conn, err = dialer.Dial("tcp", address)
	}
	if err != nil {
		return fmt.Errorf("подключение к %s: %w", address, err)
	}
	if err := conn.SetDeadline(time.Now().Add(45 * time.Second)); err != nil {
		conn.Close()
		return fmt.Errorf("таймаут соединения: %w", err)
	}

	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		conn.Close()
		return fmt.Errorf("SMTP-сессия: %w", err)
	}
	if cfg.Port != 465 {
		if err := client.StartTLS(tlsConfig); err != nil {
			client.Close()
			return fmt.Errorf("STARTTLS: %w", err)
		}
	}

	return deliver(client, cfg, payload)
}

func deliver(client *smtp.Client, cfg config, payload []byte) error {
	defer client.Close()

	if err := client.Auth(smtp.PlainAuth("", cfg.User, cfg.Password, cfg.Host)); err != nil {
		return fmt.Errorf("авторизация: %w", err)
	}
	if err := client.Mail(cfg.From); err != nil {
		return fmt.Errorf("отправитель %s: %w", cfg.From, err)
	}
	for _, recipient := range cfg.To {
		if err := client.Rcpt(recipient); err != nil {
			return fmt.Errorf("получатель %s: %w", recipient, err)
		}
	}

	writer, err := client.Data()
	if err != nil {
		return fmt.Errorf("подготовка письма: %w", err)
	}
	if _, err := writer.Write(payload); err != nil {
		writer.Close()
		return fmt.Errorf("передача письма: %w", err)
	}
	if err := writer.Close(); err != nil {
		return fmt.Errorf("завершение передачи письма: %w", err)
	}
	if err := client.Quit(); err != nil {
		return fmt.Errorf("завершение сессии: %w", err)
	}
	return nil
}
