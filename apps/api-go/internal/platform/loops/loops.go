// Package loops sends email.
package loops

import (
	"context"
	"encoding/json/v2"
	"net/http"
	"time"

	"github.com/divquan/doraf/apps/api-go/internal/platform/config"
	"github.com/divquan/doraf/apps/api-go/internal/platform/provider"
)

type Client struct {
	settings config.Loops
	provider *provider.Client
}

// New returns nil when email is not configured.
func New(settings *config.Loops) *Client {
	if settings == nil {
		return nil
	}
	return &Client{*settings, provider.NewClient("loops", 10*time.Second)}
}

// Send submits one email made from a template in Loops, and returns Loops's ID
// for it, if it gave one. Loops sends only one email for each reference. An
// error is a *provider.Error.
func (c *Client) Send(ctx context.Context, template, to, reference string, variables any) (string, error) {
	answer, err := c.provider.Call(ctx, http.MethodPost, c.settings.URL,
		http.Header{
			"Authorization":   {"Bearer " + string(c.settings.APIKey)},
			"Idempotency-Key": {reference},
		},
		struct {
			Template  string `json:"transactionalId"`
			Email     string `json:"email"`
			Variables any    `json:"dataVariables"`
		}{template, to, variables})
	if err != nil {
		return "", err
	}
	var result struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(answer, &result) // It was accepted, whatever it says.
	return result.ID, nil
}
