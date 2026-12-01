package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"html"
	"net/http"
	"time"

	"golang-rest-api/pkg/log"
)

// Notifier sends alert messages to a Telegram chat via the Bot API.
// If botToken is empty, all calls are silently skipped (alerting disabled).
type Notifier struct {
	botToken string
	chatID   string
	client   *http.Client
}

// NewNotifier creates a new Telegram notifier.
// Pass empty botToken to disable alerting.
func NewNotifier(botToken, chatID string) *Notifier {
	return &Notifier{
		botToken: botToken,
		chatID:   chatID,
		client: &http.Client{
			Timeout: 10 * time.Second,
		},
	}
}

// Enabled returns true if the notifier is configured.
func (n *Notifier) Enabled() bool {
	return n.botToken != "" && n.chatID != ""
}

type sendMessageRequest struct {
	ChatID    string `json:"chat_id"`
	Text      string `json:"text"`
	ParseMode string `json:"parse_mode"`
}

// Notify sends an alert message to the configured Telegram chat.
// If the notifier is not configured, it silently returns nil.
func (n *Notifier) Notify(ctx context.Context, message string) error {
	if !n.Enabled() {
		return nil
	}

	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", n.botToken)

	body := sendMessageRequest{
		ChatID:    n.chatID,
		Text:      message,
		ParseMode: "HTML",
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		return fmt.Errorf("telegram: failed to marshal request: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(jsonBody))
	if err != nil {
		return fmt.Errorf("telegram: failed to create request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		return fmt.Errorf("telegram: failed to send message: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("telegram: unexpected status code: %d", resp.StatusCode)
	}

	log.Info(ctx, "Telegram alert sent successfully")
	return nil
}

// NotifySyncError sends a formatted sync failure alert.
func (n *Notifier) NotifySyncError(ctx context.Context, syncErr error) error {
	msg := fmt.Sprintf(
		"🚨 <b>OSPOS Sync Failed</b>\n\n"+
			"<b>Time:</b> %s\n"+
			"<b>Error:</b> %s\n\n"+
			"The sync will retry on the next cycle.",
		time.Now().Format("2006-01-02 15:04:05 MST"),
		html.EscapeString(syncErr.Error()),
	)
	return n.Notify(ctx, msg)
}
