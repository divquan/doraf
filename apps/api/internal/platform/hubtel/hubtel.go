// Package hubtel sends SMS messages.
package hubtel

import (
	"cmp"
	"context"
	"encoding/base64"
	"encoding/json/v2"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/divquan/doraf/apps/api/internal/platform/config"
	"github.com/divquan/doraf/apps/api/internal/platform/provider"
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
// error is a *provider.Error with Hubtel's own words in it.
func (c *Client) Send(ctx context.Context, to, content, reference string) (string, error) {
	answer, err := c.submit(ctx, to, content, reference)
	if err != nil {
		return "", err
	}
	type message struct {
		MessageID string `json:"MessageId"`
	}
	var result struct {
		message
		Data message
	}
	_ = json.Unmarshal(answer, &result, json.MatchCaseInsensitiveNames(true)) // It was accepted, whatever it says.
	return cmp.Or(result.MessageID, result.Data.MessageID), nil
}

// SendCode sends a code that proves who has the phone, and returns what Hubtel
// said, for the logs. Hubtel can use it to find a message that never arrived.
func (c *Client) SendCode(ctx context.Context, to, code string, validFor time.Duration) (string, error) {
	content := fmt.Sprintf(
		"Your Dashchecker verification code is %s. It expires in %d minutes. Do not share this code.",
		code, int(validFor.Minutes()))
	answer, err := c.submit(ctx, to, content, "")
	if err != nil {
		return "", err
	}
	return c.readable(answer, content), nil
}

func (c *Client) submit(ctx context.Context, to, content, reference string) ([]byte, error) {
	answer, err := c.provider.Call(ctx, http.MethodPost, c.settings.URL,
		http.Header{"Authorization": {"Basic " + c.login()}},
		struct {
			From               string
			To                 string
			Content            string
			Type               int
			RegisteredDelivery bool
			ClientReference    string `json:",omitzero"`
		}{c.settings.SenderID, to, content, 0, true, reference})
	if err != nil {
		if failure, ok := errors.AsType[*provider.Error](err); ok && len(answer) > 0 {
			failure.Reason += ": " + c.readable(answer, content)
		}
		return nil, err
	}
	var result struct{ Status *int }
	// Some versions of the API answer without a body that says anything.
	if json.Unmarshal(answer, &result) == nil && result.Status != nil && *result.Status != 0 {
		return nil, provider.Refuse(name, http.StatusOK,
			fmt.Sprintf("message status %d: %s", *result.Status, c.readable(answer, content)))
	}
	return answer, nil
}

func (c *Client) login() string {
	return base64.StdEncoding.EncodeToString([]byte(c.settings.ClientID + ":" + string(c.settings.ClientSecret)))
}

// readable makes Hubtel's answer safe for the logs. It could repeat what we
// sent, so codes, vouchers, and our own login are taken out.
func (c *Client) readable(answer []byte, content string) string {
	text := string(answer)
	// Part of the message could hold part of a voucher, which no search finds.
	if strings.Contains(text, content[:min(len(content), 20)]) {
		return "[an answer that repeats the message]"
	}
	secrets := []string{c.login(), string(c.settings.ClientSecret)}
	for word := range strings.FieldsSeq(content) {
		if word = strings.Trim(word, ".,:"); len(word) >= 4 && strings.ContainsAny(word, "0123456789") {
			secrets = append(secrets, word)
		}
	}
	for _, secret := range secrets {
		text = strings.ReplaceAll(text, secret, "[hidden]")
	}
	return provider.Redact(text)
}
