package client

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

type recordedRequest struct {
	Method string
	Path   string
	Body   map[string]any
	Raw    string
}

func newWebhookTestServer(t *testing.T, status int, respBody string, rec *recordedRequest) *Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rec.Method = r.Method
		rec.Path = r.URL.Path
		b, _ := io.ReadAll(r.Body)
		rec.Raw = string(b)
		rec.Body = nil
		if len(b) > 0 {
			_ = json.Unmarshal(b, &rec.Body)
		}
		w.WriteHeader(status)
		_, _ = w.Write([]byte(respBody))
	}))
	t.Cleanup(srv.Close)

	c, err := New(Config{Host: srv.URL, Token: "tok"})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	return c
}

const webhookResponse = `{"id":3,"name":"sync","createdDate":1596420716699,"updatedDate":1596420716699,` +
	`"events":["page_removed","page_created","page_updated"],"configuration":{},` +
	`"url":"https://sync.example.com/hook","active":true}`

func TestCreateWebhook_SendsSecretUnderConfiguration(t *testing.T) {
	var rec recordedRequest
	c := newWebhookTestServer(t, http.StatusOK, webhookResponse, &rec)

	got, err := c.CreateWebhook(context.Background(), &Webhook{
		Name:          "sync",
		URL:           "https://sync.example.com/hook",
		Events:        []string{"page_created", "page_updated", "page_removed"},
		Active:        true,
		Configuration: map[string]string{"secret": "s3cret"},
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if rec.Method != http.MethodPost || rec.Path != "/rest/api/webhooks" {
		t.Errorf("request = %s %s, want POST /rest/api/webhooks", rec.Method, rec.Path)
	}
	if _, ok := rec.Body["id"]; ok {
		t.Errorf("create body must not include id: %s", rec.Raw)
	}
	cfg, _ := rec.Body["configuration"].(map[string]any)
	if cfg["secret"] != "s3cret" {
		t.Errorf("configuration.secret = %v, want %q", cfg["secret"], "s3cret")
	}
	if rec.Body["active"] != true || rec.Body["name"] != "sync" || rec.Body["url"] != "https://sync.example.com/hook" {
		t.Errorf("unexpected body: %s", rec.Raw)
	}
	if events, _ := rec.Body["events"].([]any); len(events) != 3 {
		t.Errorf("events = %v, want 3 entries", rec.Body["events"])
	}

	if got.ID != 3 || got.Name != "sync" || !got.Active || len(got.Events) != 3 {
		t.Errorf("unexpected decoded webhook: %+v", got)
	}
}

func TestCreateWebhook_NilConfigurationSendsEmptyObject(t *testing.T) {
	var rec recordedRequest
	c := newWebhookTestServer(t, http.StatusOK, webhookResponse, &rec)

	if _, err := c.CreateWebhook(context.Background(), &Webhook{Name: "sync", URL: "https://x", Events: []string{"page_created"}}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	cfg, ok := rec.Body["configuration"].(map[string]any)
	if !ok || len(cfg) != 0 {
		t.Errorf("configuration = %v, want {} (raw: %s)", rec.Body["configuration"], rec.Raw)
	}
	if rec.Body["active"] != false {
		t.Errorf("active = %v, want false to be sent explicitly", rec.Body["active"])
	}
}

func TestCreateWebhook_APIError(t *testing.T) {
	var rec recordedRequest
	c := newWebhookTestServer(t, http.StatusBadRequest, `{"message":"Invalid event: page_typo"}`, &rec)

	_, err := c.CreateWebhook(context.Background(), &Webhook{Name: "sync", URL: "https://x", Events: []string{"page_typo"}})
	apiErr, ok := err.(*APIError)
	if !ok {
		t.Fatalf("expected *APIError, got %T (%v)", err, err)
	}
	if apiErr.Message != "Invalid event: page_typo" {
		t.Errorf("Message = %q", apiErr.Message)
	}
}

func TestGetWebhook_Success(t *testing.T) {
	var rec recordedRequest
	c := newWebhookTestServer(t, http.StatusOK, webhookResponse, &rec)

	got, err := c.GetWebhook(context.Background(), 3)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Method != http.MethodGet || rec.Path != "/rest/api/webhooks/3" {
		t.Errorf("request = %s %s, want GET /rest/api/webhooks/3", rec.Method, rec.Path)
	}
	if got.URL != "https://sync.example.com/hook" || got.CreatedDate != 1596420716699 {
		t.Errorf("unexpected decoded webhook: %+v", got)
	}
}

func TestGetWebhook_NotFound(t *testing.T) {
	var rec recordedRequest
	c := newWebhookTestServer(t, http.StatusNotFound, `{"message":"Webhook not found"}`, &rec)

	_, err := c.GetWebhook(context.Background(), 42)
	if !IsNotFound(err) {
		t.Fatalf("expected not-found error, got %v", err)
	}
}

func TestUpdateWebhook_PutsFullObject(t *testing.T) {
	var rec recordedRequest
	c := newWebhookTestServer(t, http.StatusOK, webhookResponse, &rec)

	got, err := c.UpdateWebhook(context.Background(), 3, &Webhook{
		ID:     3,
		Name:   "sync",
		URL:    "https://sync.example.com/hook",
		Events: []string{"page_created"},
		Active: false,
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Method != http.MethodPut || rec.Path != "/rest/api/webhooks/3" {
		t.Errorf("request = %s %s, want PUT /rest/api/webhooks/3", rec.Method, rec.Path)
	}
	if _, ok := rec.Body["id"]; ok {
		t.Errorf("update body must not include id: %s", rec.Raw)
	}
	if cfg, ok := rec.Body["configuration"].(map[string]any); !ok || len(cfg) != 0 {
		t.Errorf("configuration = %v, want {} so the secret is cleared", rec.Body["configuration"])
	}
	if got.ID != 3 {
		t.Errorf("got.ID = %d, want 3", got.ID)
	}
}

func TestDeleteWebhook_Success(t *testing.T) {
	var rec recordedRequest
	c := newWebhookTestServer(t, http.StatusNoContent, ``, &rec)

	if err := c.DeleteWebhook(context.Background(), 3); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if rec.Method != http.MethodDelete || rec.Path != "/rest/api/webhooks/3" {
		t.Errorf("request = %s %s, want DELETE /rest/api/webhooks/3", rec.Method, rec.Path)
	}
}

func TestDeleteWebhook_NotFoundIsSuccess(t *testing.T) {
	var rec recordedRequest
	c := newWebhookTestServer(t, http.StatusNotFound, `{"message":"Webhook not found"}`, &rec)

	if err := c.DeleteWebhook(context.Background(), 3); err != nil {
		t.Fatalf("expected nil for already-deleted webhook, got %v", err)
	}
}

func TestDeleteWebhook_OtherErrorPropagates(t *testing.T) {
	var rec recordedRequest
	c := newWebhookTestServer(t, http.StatusForbidden, `{"message":"Not an administrator"}`, &rec)

	if err := c.DeleteWebhook(context.Background(), 3); err == nil {
		t.Fatal("expected an error, got nil")
	}
}
