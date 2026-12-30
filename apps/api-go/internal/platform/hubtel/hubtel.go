// Package hubtel sends SMS messages.
package hubtel

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"fmt"
	"net/http"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/provider"
)

const (
	name    = "hubtel"
	timeout = 10 * time.Second
)

type Client struct {
	settings config.Hubtel
	provider *provider.Client
}

// New returns nil when SMS is not configured.
func New(settings *config.Hubtel) *Client {
	if settings == nil {
		return nil
	}
	return &Client{*settings, provider.NewClient(name, timeout)}
}

// Send submits one message to a number written as 233XXXXXXXXX, and returns
// Hubtel's ID for it, if it gave one. The reference is ours, and optional. An
// error is a *provider.Error.
func (c *Client) Send(ctx context.Context, to, content, reference string) (string, error) {
	login := c.settings.ClientID + ":" + string(c.settings.ClientSecret)
	answer, err := c.provider.Call(ctx, http.MethodPost, c.settings.URL,
		http.Header{"Authorization": {"Basic " + base64.StdEncoding.EncodeToString([]byte(login))}},
		struct {
			From               string
			To                 string
			Content            string
			Type               int
			RegisteredDelivery bool
			ClientReference    string `json:",omitzero"`
		}{c.settings.SenderID, to, content, 0, true, reference})
	if err != nil {
		return "", err
	}
	var result struct {
		Status    *int
		MessageID string `json:"MessageId"`
		Data      struct {
			MessageID string `json:"MessageId"`
		}
	}
	// Some versions of the API answer without a body that says anything.
	if json.Unmarshal(answer, &result) == nil && result.Status != nil && *result.Status != 0 {
		return "", provider.Refuse(name, http.StatusOK, fmt.Sprint("message status ", *result.Status))
	}
	return cmp.Or(result.MessageID, result.Data.MessageID), nil
}

// SendCode sends a code that proves who has the phone.
func (c *Client) SendCode(ctx context.Context, to, code string, validFor time.Duration) error {
	_, err := c.Send(ctx, to, fmt.Sprintf(
		"Your Dashchecker verification code is %s. It expires in %d minutes. Do not share this code.",
		code, int(validFor.Minutes())), "")
	return err
}
