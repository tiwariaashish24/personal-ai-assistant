package integrations

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
)

type MessagingConfig struct {
	WhatsApp WhatsAppConfig
	Twilio   TwilioConfig
}

type WhatsAppConfig struct {
	AccessToken   string
	PhoneNumberID string
	APIVersion    string
	APIBase       string
}

type TwilioConfig struct {
	AccountSID string
	AuthToken  string
	FromNumber string
	APIBase    string
}

var e164PhoneNumber = regexp.MustCompile(`^\+[1-9][0-9]{6,14}$`)
var whatsappAPIVersion = regexp.MustCompile(`^v[0-9]+\.[0-9]+$`)

func validateIntegrationEndpoint(endpoint string) error {
	parsed, err := url.ParseRequestURI(endpoint)
	if err != nil || parsed.Host == "" || parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" {
		return fmt.Errorf("integration endpoint must be an absolute URL: %q", endpoint)
	}
	if parsed.Scheme == "https" {
		return nil
	}
	ip := net.ParseIP(parsed.Hostname())
	if parsed.Scheme != "http" || parsed.Hostname() != "localhost" && (ip == nil || !ip.IsLoopback()) {
		return fmt.Errorf("integration endpoint must use HTTPS or loopback HTTP: %q", endpoint)
	}
	return nil
}

func (m *Manager) WhatsAppConfigured() bool {
	return strings.TrimSpace(m.messaging.WhatsApp.AccessToken) != "" &&
		strings.TrimSpace(m.messaging.WhatsApp.PhoneNumberID) != "" &&
		whatsappAPIVersion.MatchString(strings.TrimSpace(m.messaging.WhatsApp.APIVersion))
}

func (m *Manager) TwilioConfigured() bool {
	return strings.TrimSpace(m.messaging.Twilio.AccountSID) != "" &&
		strings.TrimSpace(m.messaging.Twilio.AuthToken) != "" &&
		e164PhoneNumber.MatchString(strings.TrimSpace(m.messaging.Twilio.FromNumber))
}

func (m *Manager) SendWhatsAppMessage(ctx context.Context, recipient, body string) (string, error) {
	if err := m.ensureCommunicationAvailable(); err != nil {
		return "", err
	}
	if !m.WhatsAppConfigured() {
		return "", errors.New("WhatsApp Cloud API is not configured; run configure whatsapp")
	}
	recipient, err := NormalizeE164(recipient)
	if err != nil {
		return "", err
	}
	if body = strings.TrimSpace(body); body == "" || !utf8.ValidString(body) {
		return "", errors.New("WhatsApp message body is required and must be valid UTF-8")
	}
	if utf8.RuneCountInString(body) > 4096 {
		return "", errors.New("WhatsApp message body cannot exceed 4096 characters")
	}

	payload := struct {
		MessagingProduct string `json:"messaging_product"`
		RecipientType    string `json:"recipient_type"`
		To               string `json:"to"`
		Type             string `json:"type"`
		Text             struct {
			PreviewURL bool   `json:"preview_url"`
			Body       string `json:"body"`
		} `json:"text"`
	}{
		MessagingProduct: "whatsapp",
		RecipientType:    "individual",
		To:               strings.TrimPrefix(recipient, "+"),
		Type:             "text",
	}
	payload.Text.Body = body
	payload.Text.PreviewURL = false
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", fmt.Errorf("encode WhatsApp message: %w", err)
	}
	endpoint := strings.TrimRight(m.messaging.WhatsApp.APIBase, "/") + "/" +
		strings.Trim(m.messaging.WhatsApp.APIVersion, "/") + "/" +
		url.PathEscape(m.messaging.WhatsApp.PhoneNumberID) + "/messages"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(encoded))
	if err != nil {
		return "", fmt.Errorf("create WhatsApp message request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+m.messaging.WhatsApp.AccessToken)
	request.Header.Set("Content-Type", "application/json")
	var response struct {
		Messages []struct {
			ID string `json:"id"`
		} `json:"messages"`
	}
	if err := performMessageRequest(request, &response); err != nil {
		return "", fmt.Errorf("send WhatsApp message: %w", err)
	}
	if len(response.Messages) == 0 || response.Messages[0].ID == "" {
		return "", errors.New("WhatsApp API response did not include a message ID")
	}
	return response.Messages[0].ID, nil
}

func (m *Manager) SendSMS(ctx context.Context, recipient, body string) (string, error) {
	if err := m.ensureCommunicationAvailable(); err != nil {
		return "", err
	}
	if !m.TwilioConfigured() {
		return "", errors.New("Twilio SMS is not configured; run configure sms")
	}
	recipient, err := NormalizeE164(recipient)
	if err != nil {
		return "", err
	}
	if body = strings.TrimSpace(body); body == "" || !utf8.ValidString(body) {
		return "", errors.New("SMS body is required and must be valid UTF-8")
	}
	if utf8.RuneCountInString(body) > 1600 {
		return "", errors.New("SMS body cannot exceed 1600 characters")
	}

	form := url.Values{
		"From": {strings.TrimSpace(m.messaging.Twilio.FromNumber)},
		"To":   {recipient},
		"Body": {body},
	}
	endpoint := strings.TrimRight(m.messaging.Twilio.APIBase, "/") + "/2010-04-01/Accounts/" +
		url.PathEscape(strings.TrimSpace(m.messaging.Twilio.AccountSID)) + "/Messages.json"
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, strings.NewReader(form.Encode()))
	if err != nil {
		return "", fmt.Errorf("create Twilio SMS request: %w", err)
	}
	request.SetBasicAuth(m.messaging.Twilio.AccountSID, m.messaging.Twilio.AuthToken)
	request.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	var response struct {
		SID string `json:"sid"`
	}
	if err := performMessageRequest(request, &response); err != nil {
		return "", fmt.Errorf("send SMS: %w", err)
	}
	if response.SID == "" {
		return "", errors.New("Twilio API response did not include a message SID")
	}
	return response.SID, nil
}

func (m *Manager) TestWhatsApp(ctx context.Context) error {
	if err := m.ensureCommunicationAvailable(); err != nil {
		return err
	}
	if !m.WhatsAppConfigured() {
		return errors.New("WhatsApp Cloud API is not configured; run configure whatsapp")
	}
	endpoint := strings.TrimRight(m.messaging.WhatsApp.APIBase, "/") + "/" +
		strings.Trim(m.messaging.WhatsApp.APIVersion, "/") + "/" +
		url.PathEscape(m.messaging.WhatsApp.PhoneNumberID) + "?fields=id,display_phone_number"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("create WhatsApp test request: %w", err)
	}
	request.Header.Set("Authorization", "Bearer "+m.messaging.WhatsApp.AccessToken)
	if err := performMessageRequest(request, nil); err != nil {
		return fmt.Errorf("test WhatsApp connection: %w", err)
	}
	return nil
}

func (m *Manager) TestTwilio(ctx context.Context) error {
	if err := m.ensureCommunicationAvailable(); err != nil {
		return err
	}
	if !m.TwilioConfigured() {
		return errors.New("Twilio SMS is not configured; run configure sms")
	}
	endpoint := strings.TrimRight(m.messaging.Twilio.APIBase, "/") + "/2010-04-01/Accounts/" +
		url.PathEscape(strings.TrimSpace(m.messaging.Twilio.AccountSID)) + ".json"
	request, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return fmt.Errorf("create Twilio test request: %w", err)
	}
	request.SetBasicAuth(m.messaging.Twilio.AccountSID, m.messaging.Twilio.AuthToken)
	if err := performMessageRequest(request, nil); err != nil {
		return fmt.Errorf("test Twilio connection: %w", err)
	}
	return nil
}

func NormalizeE164(value string) (string, error) {
	value = strings.TrimSpace(value)
	if !e164PhoneNumber.MatchString(value) {
		return "", errors.New("recipient must be a phone number in E.164 format, such as +14155552671")
	}
	return value, nil
}

func (m *Manager) ensureCommunicationAvailable() error {
	stopped, err := m.store.EmergencyStopped()
	if err != nil {
		return err
	}
	if stopped {
		return errors.New("communication emergency stop is active")
	}
	return nil
}

func performMessageRequest(request *http.Request, target any) error {
	client := &http.Client{Timeout: 20 * time.Second}
	response, err := client.Do(request)
	if err != nil {
		return fmt.Errorf("call messaging provider: %w", err)
	}
	defer response.Body.Close()
	responseBody, err := io.ReadAll(io.LimitReader(response.Body, 16*1024+1))
	if err != nil {
		return fmt.Errorf("read messaging provider response: %w", err)
	}
	if len(responseBody) > 16*1024 {
		return errors.New("messaging provider response exceeded 16 KiB")
	}
	if response.StatusCode < 200 || response.StatusCode >= 300 {
		return fmt.Errorf("messaging provider returned HTTP %d: %s", response.StatusCode, strings.TrimSpace(string(responseBody)))
	}
	if target == nil {
		return nil
	}
	if err := json.Unmarshal(responseBody, target); err != nil {
		return fmt.Errorf("decode messaging provider response: %w", err)
	}
	return nil
}
