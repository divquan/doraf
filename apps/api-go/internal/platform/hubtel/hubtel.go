// Package hubtel sends SMS messages.
package hubtel

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"errors"
	"fmt"
	"io"
	"net/http"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
)

const timeout = 8 * time.Second

type Client struct {
	settings config.Hubtel
	http     *http.Client
}

// New returns nil when SMS is not configured.
func New(settings *config.Hubtel) *Client {
	if settings == nil {
		return nil
	}
	return &Client{*settings, &http.Client{Timeout: timeout}}
}

// Send submits one message to a number written as 233XXXXXXXXX. Its errors are
// for the logs: they can quote Hubtel, but never the number or the message.
func (c *Client) Send(ctx context.Context, to, content string) error {
	body, err := json.Marshal(struct {
		From               string
		To                 string
		Content            string
		Type               int
		RegisteredDelivery bool
	}{c.settings.SenderID, to, content, 0, true})
	if err != nil {
		return err
	}
	request, err := http.NewRequestWithContext(ctx, http.MethodPost, c.settings.URL, bytes.NewReader(body))
	if err != nil {
		return err
	}
	request.Header.Set("Content-Type", "application/json")
	request.SetBasicAuth(c.settings.ClientID, string(c.settings.ClientSecret))
	response, err := c.http.Do(request)
	if err != nil {
		return fmt.Errorf("hubtel: %w", err)
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, 64<<10))
	if response.StatusCode < 200 || response.StatusCode > 299 {
		return fmt.Errorf("hubtel answered %d", response.StatusCode)
	}
	if err != nil {
		return fmt.Errorf("hubtel: %w", err)
	}
	var result struct {
		Status *int
	}
	// Some versions of the API answer without a body that says anything.
	if json.Unmarshal(answer, &result) == nil && result.Status != nil && *result.Status != 0 {
		return errors.New(fmt.Sprint("hubtel refused the message with status ", *result.Status))
	}
	return nil
}
