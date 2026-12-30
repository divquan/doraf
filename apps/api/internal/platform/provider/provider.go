// Package provider calls other companies' APIs, and tells a refusal from not
// knowing what happened.
package provider

import (
	"bytes"
	"context"
	"encoding/json/v2"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"
	"time"
)

const maxAnswer = 1 << 20

// Error is for the logs and never for a caller.
type Error struct {
	Provider string
	// Refused means the provider certainly did not do it. Otherwise it may
	// have, so doing it again could do it twice.
	Refused bool
	Status  int // 0 when there was no answer
	Reason  string
}

func (e *Error) Error() string {
	outcome := "outcome unknown"
	if e.Refused {
		outcome = "refused"
	}
	return fmt.Sprintf("%s %s, status %d: %s", e.Provider, outcome, e.Status, e.Reason)
}

// Refuse makes an Error for a provider that answered but said no. Contacts are
// removed from the reason.
func Refuse(name string, status int, reason string) *Error {
	return &Error{name, true, status, Redact(reason)}
}

// Unsure makes an Error for an answer that leaves the outcome open. Contacts
// are removed from the reason.
func Unsure(name string, status int, reason string) *Error {
	return &Error{name, false, status, Redact(reason)}
}

// Client calls one provider.
type Client struct {
	name string
	http *http.Client
}

func NewClient(name string, timeout time.Duration) *Client {
	return &Client{name, &http.Client{
		Timeout: timeout,
		// A redirect could carry a key, a voucher, or a payment elsewhere.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}}
}

// Call sends body as JSON, or nothing when body is nil, and returns the answer.
// Every error it returns is an *Error. None quotes the answer, because a
// provider can repeat the message it was given, vouchers included.
func (c *Client) Call(ctx context.Context, method, url string, header http.Header, body any) ([]byte, error) {
	var content io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, Refuse(c.name, 0, "the request could not be encoded")
		}
		content = bytes.NewReader(encoded)
	}
	request, err := http.NewRequestWithContext(ctx, method, url, content)
	if err != nil {
		return nil, Refuse(c.name, 0, "the request could not be made")
	}
	for name, values := range header {
		request.Header[name] = values
	}
	request.Header.Set("Content-Type", "application/json")
	response, err := c.http.Do(request)
	if err != nil {
		return nil, Unsure(c.name, 0, err.Error())
	}
	defer response.Body.Close()
	answer, err := io.ReadAll(io.LimitReader(response.Body, maxAnswer))
	switch status := response.StatusCode; {
	case status >= 400 && status < 500 && status != http.StatusRequestTimeout:
		return answer, Refuse(c.name, status, http.StatusText(status))
	case status < 200 || status > 299:
		return answer, Unsure(c.name, status, http.StatusText(status))
	case err != nil:
		return nil, Unsure(c.name, status, err.Error())
	}
	return answer, nil
}

var (
	emails = regexp.MustCompile(`(?i)[a-z0-9._%+-]+(@|%40)[a-z0-9.-]+\.[a-z]{2,}`)
	phones = regexp.MustCompile(`\+?233\d{9}|\b0\d{9}\b`)
	spaces = regexp.MustCompile(`\s+`)
)

// Redact makes a provider's own words safe for the logs.
func Redact(text string) string {
	text = strings.ToValidUTF8(text, "?")
	text = emails.ReplaceAllString(text, "[email]")
	text = phones.ReplaceAllString(text, "[phone]")
	text = spaces.ReplaceAllString(text, " ")
	if characters := []rune(text); len(characters) > 200 {
		return string(characters[:200]) + "…"
	}
	return text
}
