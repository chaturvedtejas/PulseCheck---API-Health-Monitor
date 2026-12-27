package services

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"mime"
	"net"
	"net/mail"
	"net/smtp"
	"os"
	"strconv"
	"strings"
	"time"

	"pulsecheck/backend/models"
)

type SMTPConfig struct {
	Host     string
	Port     string
	Username string
	Password string
	From     string
}

type AlertManager struct {
	checker *HealthChecker
	smtp    SMTPConfig
}

func NewAlertManager(checker *HealthChecker) *AlertManager {
	return &AlertManager{
		checker: checker,
		smtp: SMTPConfig{
			Host: os.Getenv("SMTP_HOST"), Port: os.Getenv("SMTP_PORT"),
			Username: os.Getenv("SMTP_USERNAME"), Password: os.Getenv("SMTP_PASSWORD"),
			From: os.Getenv("SMTP_FROM"),
		},
	}
}

func (a *AlertManager) Notify(ctx context.Context, endpoint models.Endpoint, result models.CheckResult) error {
	event := "DOWN"
	if result.Status == models.StatusUP {
		event = "RECOVERED"
	}
	payload, err := json.Marshal(map[string]any{
		"event": event, "endpoint": endpoint.Name, "status": result.Status,
		"statusCode": result.StatusCode, "responseTimeMs": result.ResponseTime,
		"checkedAt": result.LastChecked, "error": result.Error,
	})
	if err != nil {
		return err
	}
	var failures []error
	if endpoint.AlertWebhook != "" {
		if err := a.checker.SendWebhook(ctx, endpoint.AlertWebhook, payload); err != nil {
			failures = append(failures, fmt.Errorf("webhook alert: %w", err))
		}
	}
	if endpoint.AlertEmail != "" {
		if err := a.sendEmail(endpoint.AlertEmail, endpoint.Name, event, result); err != nil {
			failures = append(failures, fmt.Errorf("email alert: %w", err))
		}
	}
	return errors.Join(failures...)
}

func (a *AlertManager) sendEmail(recipient, endpoint, event string, result models.CheckResult) error {
	config := a.smtp
	if config.Host == "" || config.From == "" {
		return errors.New("SMTP_HOST and SMTP_FROM must be configured to send email alerts")
	}
	from, err := mail.ParseAddress(config.From)
	if err != nil {
		return errors.New("SMTP_FROM must be a valid email address")
	}
	if config.Port == "" {
		config.Port = "587"
	}
	port, err := strconv.Atoi(config.Port)
	if err != nil || port < 1 || port > 65535 {
		return errors.New("SMTP_PORT must be a valid TCP port")
	}
	address := net.JoinHostPort(config.Host, config.Port)
	conn, err := net.DialTimeout("tcp", address, 10*time.Second)
	if err != nil {
		return fmt.Errorf("connect to SMTP server: %w", err)
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))
	client, err := smtp.NewClient(conn, config.Host)
	if err != nil {
		return fmt.Errorf("start SMTP client: %w", err)
	}
	defer client.Close()
	if ok, _ := client.Extension("STARTTLS"); !ok {
		return errors.New("SMTP server does not support required STARTTLS encryption")
	}
	if err := client.StartTLS(&tls.Config{ServerName: config.Host, MinVersion: tls.VersionTLS12}); err != nil {
		return fmt.Errorf("start SMTP TLS: %w", err)
	}
	if config.Username != "" {
		if err := client.Auth(smtp.PlainAuth("", config.Username, config.Password, config.Host)); err != nil {
			return fmt.Errorf("SMTP authentication failed: %w", err)
		}
	}
	name := strings.Map(func(r rune) rune {
		if r == '\r' || r == '\n' {
			return ' '
		}
		return r
	}, endpoint)
	statusCode := "N/A"
	if result.StatusCode != nil {
		statusCode = strconv.Itoa(*result.StatusCode)
	}
	responseTime := "N/A"
	if result.ResponseTime != nil {
		responseTime = strconv.FormatInt(*result.ResponseTime, 10)
	}
	message := fmt.Sprintf(
		"From: %s\r\nTo: %s\r\nSubject: %s\r\nContent-Type: text/plain; charset=UTF-8\r\n\r\nEndpoint %q is %s.\r\nChecked at: %s\r\nHTTP status: %v\r\nResponse time: %v ms\r\nReason: %s\r\n",
		from.Address, recipient, mime.QEncoding.Encode("utf-8", fmt.Sprintf("PulseCheck %s: %s", event, name)), name, result.Status, result.LastChecked,
		statusCode, responseTime, strings.ReplaceAll(result.Error, "\r", " "),
	)
	if err := client.Mail(from.Address); err != nil {
		return err
	}
	if err := client.Rcpt(recipient); err != nil {
		return err
	}
	writer, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := writer.Write([]byte(message)); err != nil {
		writer.Close()
		return err
	}
	if err := writer.Close(); err != nil {
		return err
	}
	return client.Quit()
}

// LogAlertFailure reports delivery errors without interrupting monitoring.
func LogAlertFailure(err error) {
	if err != nil {
		log.Printf("PulseCheck alert delivery failed: %v", err)
	}
}
