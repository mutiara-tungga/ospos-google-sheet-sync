package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	pkgErr "golang-rest-api/pkg/error"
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
	ChatID string `json:"chat_id"`
	Text   string `json:"text"`
}

// Notify sends an alert message to the configured Telegram chat.
// If the notifier is not configured, it silently returns nil.
func (n *Notifier) Notify(ctx context.Context, message string) error {
	if !n.Enabled() {
		return nil
	}

	url := fmt.Sprintf("https://api.telegram.org/bot%s/sendMessage", n.botToken)

	body := sendMessageRequest{
		ChatID: n.chatID,
		Text:   message,
	}

	jsonBody, err := json.Marshal(body)
	if err != nil {
		return n.logAndWrap(telegramErrorParams{ctx: ctx, message: "failed to marshal request", cause: err})
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(jsonBody))
	if err != nil {
		return n.logAndWrap(telegramErrorParams{ctx: ctx, message: "failed to create request", cause: err})
	}
	req.Header.Set("Content-Type", "application/json")

	resp, err := n.client.Do(req)
	if err != nil {
		return n.logAndWrap(telegramErrorParams{ctx: ctx, message: "failed to send message", cause: err})
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		err := fmt.Errorf("unexpected status code: %d", resp.StatusCode)
		return n.logAndWrap(telegramErrorParams{ctx: ctx, message: "send message failed", cause: err})
	}

	log.Info(ctx, "Telegram alert sent successfully")
	return nil
}

type telegramErrorParams struct {
	ctx     context.Context
	message string
	cause   error
}

func (n *Notifier) logAndWrap(params telegramErrorParams) error {
	return pkgErr.WrapAndLog(pkgErr.WrapAndLogParams{
		Context:       params.ctx,
		CustomError:   pkgErr.NewInternalError("telegram: "+params.message, "TELEGRAM_NOTIFICATION_FAILED"),
		OriginalError: params.cause,
	})
}
