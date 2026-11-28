package integrations

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
)

func TestSendWhatsAppAndSMSUseConfiguredProviderAPIs(t *testing.T) {
	requests := 0
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		requests++
		switch request.URL.Path {
		case "/v22.0/123456789/messages":
			if request.Method != http.MethodPost || request.Header.Get("Authorization") != "Bearer whatsapp-token" {
				t.Errorf("WhatsApp request method/header = %s / %q", request.Method, request.Header.Get("Authorization"))
			}
			var payload struct {
				MessagingProduct string `json:"messaging_product"`
				To               string `json:"to"`
				Type             string `json:"type"`
				Text             struct {
					Body string `json:"body"`
				} `json:"text"`
			}
			if err := json.NewDecoder(request.Body).Decode(&payload); err != nil {
				t.Errorf("decode WhatsApp payload: %v", err)
			}
			if payload.MessagingProduct != "whatsapp" || payload.To != "14155552671" || payload.Type != "text" || payload.Text.Body != "Hello from JARVIS" {
				t.Errorf("unexpected WhatsApp payload: %#v", payload)
			}
			_, _ = writer.Write([]byte(`{"messages":[{"id":"wamid.1"}]}`))
		case "/2010-04-01/Accounts/AC123/Messages.json":
			if request.Method != http.MethodPost {
				t.Errorf("Twilio request method = %s", request.Method)
			}
			username, password, ok := request.BasicAuth()
			if !ok || username != "AC123" || password != "twilio-token" {
				t.Errorf("Twilio basic auth = %q, %q, %v", username, password, ok)
			}
			if err := request.ParseForm(); err != nil {
				t.Errorf("parse Twilio form: %v", err)
			}
			if request.Form.Get("From") != "+14155550100" || request.Form.Get("To") != "+14155552671" || request.Form.Get("Body") != "Hello from JARVIS" {
				t.Errorf("unexpected Twilio form: %#v", request.Form)
			}
			_, _ = writer.Write([]byte(`{"sid":"SM123"}`))
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	store, err := OpenStore(filepath.Join(t.TempDir(), "messaging.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	manager, err := NewManager(store, newMemoryVault(), GoogleOAuthConfig{}, MessagingConfig{
		WhatsApp: WhatsAppConfig{
			AccessToken:   "whatsapp-token",
			PhoneNumberID: "123456789",
			APIVersion:    "v22.0",
			APIBase:       server.URL,
		},
		Twilio: TwilioConfig{
			AccountSID: "AC123",
			AuthToken:  "twilio-token",
			FromNumber: "+14155550100",
			APIBase:    server.URL,
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	whatsAppID, err := manager.SendWhatsAppMessage(context.Background(), "+14155552671", "Hello from JARVIS")
	if err != nil || whatsAppID != "wamid.1" {
		t.Fatalf("WhatsApp result = %q, error = %v", whatsAppID, err)
	}
	smsID, err := manager.SendSMS(context.Background(), "+14155552671", "Hello from JARVIS")
	if err != nil || smsID != "SM123" {
		t.Fatalf("SMS result = %q, error = %v", smsID, err)
	}
	if requests != 2 {
		t.Fatalf("provider requests = %d, want 2", requests)
	}
	if _, err := manager.SendSMS(context.Background(), "not-a-number", "No send"); err == nil {
		t.Fatal("expected invalid recipient to be rejected")
	}
	if requests != 2 {
		t.Fatalf("invalid recipient sent a provider request; requests = %d", requests)
	}
	if err := store.SetEmergencyStopped(true); err != nil {
		t.Fatal(err)
	}
	if _, err := manager.SendSMS(context.Background(), "+14155552671", "Blocked"); err == nil {
		t.Fatal("expected the communication emergency stop to block sending")
	}
	if requests != 2 {
		t.Fatalf("emergency stop sent a provider request; requests = %d", requests)
	}
}

func TestMessagingEndpointsRejectRemoteHTTP(t *testing.T) {
	store, err := OpenStore(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	_, err = NewManager(store, newMemoryVault(), GoogleOAuthConfig{}, MessagingConfig{
		Twilio: TwilioConfig{APIBase: "http://example.com"},
	})
	if err == nil {
		t.Fatal("expected remote HTTP messaging endpoint to be rejected")
	}
}

func TestMessagingConnectionChecksAndStatus(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		switch request.URL.Path {
		case "/v22.0/123456":
			if request.Method != http.MethodGet || request.Header.Get("Authorization") != "Bearer token" {
				t.Errorf("WhatsApp test request = %s, %q", request.Method, request.Header.Get("Authorization"))
			}
		case "/2010-04-01/Accounts/AC123.json":
			if request.Method != http.MethodGet {
				t.Errorf("Twilio test request method = %s", request.Method)
			}
			if username, password, ok := request.BasicAuth(); !ok || username != "AC123" || password != "token" {
				t.Errorf("Twilio test request auth = %q, %q, %v", username, password, ok)
			}
		default:
			http.NotFound(writer, request)
		}
	}))
	defer server.Close()

	store, err := OpenStore(filepath.Join(t.TempDir(), "status.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	manager, err := NewManager(store, newMemoryVault(), GoogleOAuthConfig{}, MessagingConfig{
		WhatsApp: WhatsAppConfig{
			AccessToken:   "token",
			PhoneNumberID: "123456",
			APIVersion:    "v22.0",
			APIBase:       server.URL,
		},
		Twilio: TwilioConfig{
			AccountSID: "AC123",
			AuthToken:  "token",
			FromNumber: "+14155550100",
			APIBase:    server.URL,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if err := manager.TestWhatsApp(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := manager.TestTwilio(context.Background()); err != nil {
		t.Fatal(err)
	}
	statuses, err := manager.Status()
	if err != nil {
		t.Fatal(err)
	}
	if len(statuses) != 5 || !statuses[1].Configured || !statuses[2].Configured ||
		statuses[3].Provider != WhatsAppDesktop || statuses[4].Provider != Outlook {
		t.Fatalf("unexpected integration status: %#v", statuses)
	}
}
