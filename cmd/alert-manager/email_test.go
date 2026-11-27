package main

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

func TestSMTPEmailSenderSendsMessageWithoutTLS(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	messageCh := make(chan string, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			return
		}
		defer conn.Close()
		fmt.Fprint(conn, "220 test ESMTP\r\n")
		scanner := bufio.NewScanner(conn)
		var message strings.Builder
		inData := false
		for scanner.Scan() {
			line := scanner.Text()
			if inData {
				if line == "." {
					inData = false
					messageCh <- message.String()
					fmt.Fprint(conn, "250 queued\r\n")
					continue
				}
				message.WriteString(line + "\n")
				continue
			}
			switch {
			case strings.HasPrefix(line, "EHLO"), strings.HasPrefix(line, "MAIL FROM"), strings.HasPrefix(line, "RCPT TO"):
				fmt.Fprint(conn, "250 OK\r\n")
			case strings.HasPrefix(line, "DATA"):
				inData = true
				fmt.Fprint(conn, "354 end with .\r\n")
			case strings.HasPrefix(line, "QUIT"):
				fmt.Fprint(conn, "221 bye\r\n")
				return
			default:
				fmt.Fprint(conn, "250 OK\r\n")
			}
		}
	}()
	sender := newSMTPEmailSender(listener.Addr().String(), "", "", "none")
	class, code, err := sender.Send(context.Background(), "alerts@example.com", []string{"oncall@example.com"}, "Alert subject", "Alert body")
	if err != nil || class != "success" || code != 250 {
		t.Fatalf("class=%s code=%d err=%v", class, code, err)
	}
	select {
	case message := <-messageCh:
		if !strings.Contains(message, "Subject: Alert subject") || !strings.Contains(message, "To: oncall@example.com") || !strings.Contains(message, "Alert body") {
			t.Fatalf("message = %q", message)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("SMTP message was not delivered")
	}
}

func TestEmailConfigAndSubjectValidation(t *testing.T) {
	if _, err := parseEmailConfig(`{"to":[]}`); err == nil {
		t.Fatal("empty recipients accepted")
	}
	cfg, err := parseEmailConfig(`{"to":["oncall@example.com","ops@example.com"]}`)
	if err != nil || len(cfg.To) != 2 {
		t.Fatalf("cfg=%+v err=%v", cfg, err)
	}
	recipients, err := validateEmailRecipients(cfg.To)
	if err != nil || len(recipients) != 2 {
		t.Fatalf("recipients=%v err=%v", recipients, err)
	}
	if _, err := validateEmailRecipients([]string{"not-an-address"}); err == nil {
		t.Fatal("invalid recipient accepted")
	}
	subject := emailSubject("", alertNotificationPayload{Severity: "critical", Status: "firing", Summary: "node\nlost"})
	if strings.ContainsAny(subject, "\r\n") {
		t.Fatalf("subject contains CR/LF: %q", subject)
	}
}
