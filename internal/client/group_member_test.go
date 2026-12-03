package client

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestAddUserToGroup_Success(t *testing.T) {
	var gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.EscapedPath()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c, _ := New(Config{Host: srv.URL, Token: "tok"})
	if err := c.AddUserToGroup(context.Background(), "alice", "dev team"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotMethod != http.MethodPut {
		t.Errorf("method = %q, want %q", gotMethod, http.MethodPut)
	}
	if want := "/rest/api/user/alice/group/dev%20team"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}
}

func TestAddUserToGroup_RESTError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"No user found with username: alice"}`))
	}))
	defer srv.Close()

	c, _ := New(Config{Host: srv.URL, Token: "tok"})
	err := c.AddUserToGroup(context.Background(), "alice", "developers")
	if !IsNotFound(err) {
		t.Fatalf("expected a 404 APIError, got %v", err)
	}
}

func TestAddUserToGroup_FallsBackToRPCWhenRESTEndpointMissing(t *testing.T) {
	var gotBody map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case jsonRPCPath:
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &gotBody)
			_, _ = w.Write([]byte(`{"result": true, "jsonrpc": "2.0", "id": 1}`))
		default:
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte(`<html><body>404 - Page Not Found</body></html>`))
		}
	}))
	defer srv.Close()

	c, _ := New(Config{Host: srv.URL, Token: "tok"})
	if err := c.AddUserToGroup(context.Background(), "alice", "developers"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotBody["method"] != "addUserToGroup" {
		t.Errorf("RPC method = %v, want %q", gotBody["method"], "addUserToGroup")
	}
	params, ok := gotBody["params"].([]any)
	if !ok || len(params) != 2 || params[0] != "alice" || params[1] != "developers" {
		t.Errorf("RPC params = %+v, want [\"alice\", \"developers\"]", gotBody["params"])
	}
}

func TestRemoveUserFromGroup_Success(t *testing.T) {
	var gotMethod, gotPath string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotPath = r.URL.EscapedPath()
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	c, _ := New(Config{Host: srv.URL, Token: "tok"})
	if err := c.RemoveUserFromGroup(context.Background(), "alice", "developers"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotMethod != http.MethodDelete {
		t.Errorf("method = %q, want %q", gotMethod, http.MethodDelete)
	}
	if want := "/rest/api/user/alice/group/developers"; gotPath != want {
		t.Errorf("path = %q, want %q", gotPath, want)
	}
}

func TestRemoveUserFromGroup_AlreadyGone(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"group not found"}`))
	}))
	defer srv.Close()

	c, _ := New(Config{Host: srv.URL, Token: "tok"})
	if err := c.RemoveUserFromGroup(context.Background(), "alice", "developers"); err != nil {
		t.Fatalf("expected nil for an already-absent membership, got %v", err)
	}
}

func TestRemoveUserFromGroup_FallsBackToRPC(t *testing.T) {
	var gotMethod any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == jsonRPCPath {
			var body map[string]any
			b, _ := io.ReadAll(r.Body)
			_ = json.Unmarshal(b, &body)
			gotMethod = body["method"]
			_, _ = w.Write([]byte(`{"result": true}`))
			return
		}
		w.WriteHeader(http.StatusMethodNotAllowed)
	}))
	defer srv.Close()

	c, _ := New(Config{Host: srv.URL, Token: "tok"})
	if err := c.RemoveUserFromGroup(context.Background(), "alice", "developers"); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gotMethod != "removeUserFromGroup" {
		t.Errorf("RPC method = %v, want %q", gotMethod, "removeUserFromGroup")
	}
}

// memberOfServer serves totalGroups groups named group-0..group-N over
// paginated GET /rest/api/user/memberof responses.
func memberOfServer(t *testing.T, totalGroups int, requests *int) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/rest/api/user/memberof" {
			t.Errorf("unexpected request: %s %s", r.Method, r.URL.Path)
			w.WriteHeader(http.StatusNotFound)
			return
		}
		*requests++
		if got := r.URL.Query().Get("username"); got != "alice" {
			t.Errorf("username = %q, want %q", got, "alice")
		}
		var start, limit int
		_, _ = fmt.Sscan(r.URL.Query().Get("start"), &start)
		_, _ = fmt.Sscan(r.URL.Query().Get("limit"), &limit)

		page := groupPage{Start: start, Limit: limit}
		for i := start; i < totalGroups && i < start+limit; i++ {
			page.Results = append(page.Results, Group{Name: fmt.Sprintf("group-%d", i), Type: "group"})
		}
		page.Size = len(page.Results)
		_ = json.NewEncoder(w).Encode(page)
	}))
}

func TestIsUserInGroup_FoundOnSecondPage(t *testing.T) {
	var requests int
	srv := memberOfServer(t, memberOfPageSize+10, &requests)
	defer srv.Close()

	c, _ := New(Config{Host: srv.URL, Token: "tok"})
	ok, err := c.IsUserInGroup(context.Background(), "alice", fmt.Sprintf("group-%d", memberOfPageSize+5))
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected membership to be found")
	}
	if requests != 2 {
		t.Errorf("requests = %d, want 2", requests)
	}
}

func TestIsUserInGroup_NotFound(t *testing.T) {
	var requests int
	srv := memberOfServer(t, 3, &requests)
	defer srv.Close()

	c, _ := New(Config{Host: srv.URL, Token: "tok"})
	ok, err := c.IsUserInGroup(context.Background(), "alice", "developers")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if ok {
		t.Error("expected membership not to be found")
	}
	if requests != 1 {
		t.Errorf("requests = %d, want 1", requests)
	}
}

func TestIsUserInGroup_UserNotFound(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`{"message":"No user found with username: alice"}`))
	}))
	defer srv.Close()

	c, _ := New(Config{Host: srv.URL, Token: "tok"})
	_, err := c.IsUserInGroup(context.Background(), "alice", "developers")
	if !IsNotFound(err) {
		t.Fatalf("expected a 404 APIError, got %v", err)
	}
}

func TestIsUserInGroup_FallsBackToRPC(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == jsonRPCPath {
			_, _ = w.Write([]byte(`{"result": ["confluence-users", "developers"]}`))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		_, _ = w.Write([]byte(`<html>not found</html>`))
	}))
	defer srv.Close()

	c, _ := New(Config{Host: srv.URL, Token: "tok"})
	ok, err := c.IsUserInGroup(context.Background(), "alice", "developers")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if !ok {
		t.Error("expected membership to be found via RPC")
	}
}
