package client

import (
	"context"
	"strconv"
)

// Webhook is a Confluence Data Center webhook (Confluence 7.7+), as managed
// via /rest/api/webhooks. See
// https://developer.atlassian.com/server/confluence/webhooks/.
//
// Confluence does not return the secret on read: Configuration comes back
// as an empty object even when a secret is set.
type Webhook struct {
	ID     int64    `json:"id,omitempty"`
	Name   string   `json:"name"`
	URL    string   `json:"url"`
	Events []string `json:"events"`
	Active bool     `json:"active"`
	// Configuration carries the optional "secret" key used to sign
	// deliveries. It is always sent (as {} when empty) so that an update
	// without a secret clears any previously set one.
	Configuration map[string]string `json:"configuration"`
	CreatedDate   int64             `json:"createdDate,omitempty"`
	UpdatedDate   int64             `json:"updatedDate,omitempty"`
}

func webhookPath(id int64) string {
	return "/rest/api/webhooks/" + strconv.FormatInt(id, 10)
}

// requestBody returns the body to send for create/update: the ID and
// server-managed timestamps are left out, and Configuration is never null.
func (w *Webhook) requestBody() *Webhook {
	body := &Webhook{
		Name:          w.Name,
		URL:           w.URL,
		Events:        w.Events,
		Active:        w.Active,
		Configuration: w.Configuration,
	}
	if body.Configuration == nil {
		body.Configuration = map[string]string{}
	}
	if body.Events == nil {
		body.Events = []string{}
	}
	return body
}

// CreateWebhook registers a new webhook via POST /rest/api/webhooks. There is
// no legacy JSON-RPC fallback: the remote API never exposed webhooks.
func (c *Client) CreateWebhook(ctx context.Context, w *Webhook) (*Webhook, error) {
	var out Webhook
	if err := c.do(ctx, "POST", "/rest/api/webhooks", w.requestBody(), &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// GetWebhook fetches a webhook by ID. It returns an *APIError with StatusCode
// 404 (check with IsNotFound) if the webhook does not exist.
func (c *Client) GetWebhook(ctx context.Context, id int64) (*Webhook, error) {
	var out Webhook
	if err := c.do(ctx, "GET", webhookPath(id), nil, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// UpdateWebhook replaces a webhook's definition via PUT
// /rest/api/webhooks/{id} with the full object.
func (c *Client) UpdateWebhook(ctx context.Context, id int64, w *Webhook) (*Webhook, error) {
	var out Webhook
	if err := c.do(ctx, "PUT", webhookPath(id), w.requestBody(), &out); err != nil {
		return nil, err
	}
	if out.ID == 0 {
		// Tolerate an empty 2xx response body.
		return c.GetWebhook(ctx, id)
	}
	return &out, nil
}

// DeleteWebhook deletes a webhook by ID. Deleting an already-absent webhook
// is not an error.
func (c *Client) DeleteWebhook(ctx context.Context, id int64) error {
	err := c.do(ctx, "DELETE", webhookPath(id), nil, nil)
	if err != nil && IsNotFound(err) {
		return nil
	}
	return err
}
