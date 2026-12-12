package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"lisa/internal/integrations"
)

func (e *Engine) runMessagingAITool(input, name string, arguments json.RawMessage) (string, error) {
	return e.runMessagingAIToolContext(context.Background(), input, name, arguments)
}

func (e *Engine) runMessagingAIToolContext(ctx context.Context, input, name string, arguments json.RawMessage) (string, error) {
	var args struct {
		Recipient *string `json:"recipient"`
		Body      *string `json:"body"`
	}
	if err := decodeToolArguments(arguments, &args); err != nil {
		return "", err
	}
	if args.Recipient == nil || args.Body == nil {
		return "", errors.New("recipient and body are required")
	}
	recipient, err := integrations.NormalizeE164(*args.Recipient)
	if err != nil {
		return "", err
	}
	body := strings.TrimSpace(*args.Body)
	if body == "" || !utf8.ValidString(body) {
		return "", errors.New("message body is required and must be valid UTF-8")
	}

	provider := integrations.TwilioSMS
	providerName := "SMS"
	maxLength := 1600
	if name == "send_whatsapp" {
		provider = integrations.WhatsApp
		providerName = "WhatsApp"
		maxLength = 4096
	}
	if utf8.RuneCountInString(body) > maxLength {
		return "", fmt.Errorf("%s message cannot exceed %d characters", providerName, maxLength)
	}
	if name == "send_whatsapp" && !e.integrations.WhatsAppConfigured() {
		return "WhatsApp Cloud API is not configured yet. Let the user know they can configure it from Connections.", nil
	}
	if name == "send_sms" && !e.integrations.TwilioConfigured() {
		return "Twilio SMS is not configured yet. Let the user know they can configure it from Connections.", nil
	}

	prompt := fmt.Sprintf("Send this %s message to %s?\n\n%s", providerName, recipient, body)
	return e.authorizeProviderMessage(ctx, input, provider, recipient, prompt, func(actionCtx context.Context) (string, error) {
		actionCtx, cancel := context.WithTimeout(actionCtx, 30*time.Second)
		defer cancel()
		if name == "send_whatsapp" {
			id, err := e.integrations.SendWhatsAppMessage(actionCtx, recipient, body)
			if err != nil {
				return "", err
			}
			return fmt.Sprintf("Sent WhatsApp message %s to %s.", id, recipient), nil
		}
		id, err := e.integrations.SendSMS(actionCtx, recipient, body)
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("Sent SMS %s to %s.", id, recipient), nil
	})
}

func (e *Engine) authorizeProviderMessage(
	ctx context.Context, input, provider, recipient, prompt string,
	operation func(context.Context) (string, error),
) (string, error) {
	if strings.TrimSpace(input) == "" || operation == nil {
		return "", errors.New("cannot authorize an incomplete messaging action")
	}
	account := "default"
	action := "send_message"
	stopped, err := e.integrations.EmergencyStopped()
	if err != nil {
		return "", err
	}
	if stopped {
		return "", e.recordProviderActionFailure(provider, account, action, recipient,
			errors.New("communication emergency stop is active"), "denied")
	}
	decision, err := e.integrations.PermissionFor(provider, account, action, recipient)
	if err != nil {
		return "", err
	}
	if decision == integrations.Deny {
		return "", e.recordProviderActionFailure(provider, account, action, recipient,
			fmt.Errorf("sending messages to %s is denied by the saved %s permission policy", recipient, provider), "denied")
	}
	return "", e.queueConfirmationContext(ctx, input, prompt, func(actionCtx context.Context) (string, error) {
		stopped, checkErr := e.integrations.EmergencyStopped()
		if checkErr != nil {
			return "", checkErr
		}
		if stopped {
			return "", e.recordProviderActionFailure(provider, account, action, recipient,
				errors.New("communication emergency stop is active"), "denied")
		}
		currentDecision, checkErr := e.integrations.PermissionFor(provider, account, action, recipient)
		if checkErr != nil {
			return "", checkErr
		}
		if currentDecision == integrations.Deny {
			return "", e.recordProviderActionFailure(provider, account, action, recipient,
				fmt.Errorf("sending messages to %s is denied by the saved %s permission policy", recipient, provider), "denied")
		}
		return e.executeAndAudit(integrations.AuditEvent{
			Provider: provider,
			Account:  account,
			Action:   action,
			Target:   recipient,
		}, func() (string, error) { return operation(actionCtx) })
	})
}

func (e *Engine) recordProviderActionFailure(provider, account, action, target string, operationErr error, result string) error {
	auditErr := e.integrations.RecordAudit(integrations.AuditEvent{
		Provider: provider,
		Account:  account,
		Action:   action,
		Target:   target,
		Result:   result,
	})
	if auditErr != nil {
		return errors.Join(operationErr, fmt.Errorf("record communication activity: %w", auditErr))
	}
	return operationErr
}
