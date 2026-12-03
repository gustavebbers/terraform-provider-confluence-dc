package client

import (
	"context"
	"fmt"
	"net/url"
)

// memberOfPageSize is the page size requested from GET /rest/api/user/memberof.
const memberOfPageSize = 200

// groupPage is a page of groups as returned by Confluence's paginated REST
// endpoints (e.g. GET /rest/api/user/memberof).
type groupPage struct {
	Results []Group `json:"results"`
	Start   int     `json:"start"`
	Limit   int     `json:"limit"`
	Size    int     `json:"size"`
}

func userGroupPath(username, groupName string) string {
	return "/rest/api/user/" + url.PathEscape(username) + "/group/" + url.PathEscape(groupName)
}

// AddUserToGroup adds an existing user to an existing group via
// PUT /rest/api/user/{username}/group/{groupName}, falling back to the legacy
// JSON-RPC API (see jsonrpc.go) if that endpoint isn't found. Adding a user
// who is already a member is not an error on Confluence's side.
//
// Like group creation, membership changes delegate to Confluence's
// configured user directory; a read-only directory makes this fail with the
// error Confluence returns for that case.
func (c *Client) AddUserToGroup(ctx context.Context, username, groupName string) error {
	err := c.do(ctx, "PUT", userGroupPath(username, groupName), nil, nil)
	if err == nil || !isRouteNotFound(err) {
		return err
	}
	return c.rpcCall(ctx, "addUserToGroup", []any{username, groupName}, nil)
}

// RemoveUserFromGroup removes a user from a group via
// DELETE /rest/api/user/{username}/group/{groupName}, with the same JSON-RPC
// fallback as AddUserToGroup. It is idempotent: a 404 from Confluence (user,
// group, or membership already gone) is not treated as an error.
func (c *Client) RemoveUserFromGroup(ctx context.Context, username, groupName string) error {
	err := c.do(ctx, "DELETE", userGroupPath(username, groupName), nil, nil)
	if err == nil {
		return nil
	}
	if isRouteNotFound(err) {
		return c.rpcCall(ctx, "removeUserFromGroup", []any{username, groupName}, nil)
	}
	if IsNotFound(err) {
		return nil
	}
	return err
}

// IsUserInGroup reports whether username is a member of groupName. It pages
// through GET /rest/api/user/memberof (a user typically belongs to far fewer
// groups than a large group has members), falling back to the JSON-RPC
// getUserGroups method if that endpoint isn't found. It returns an *APIError
// with StatusCode 404 (check with IsNotFound) if the user does not exist.
func (c *Client) IsUserInGroup(ctx context.Context, username, groupName string) (bool, error) {
	for start := 0; ; {
		q := url.Values{}
		q.Set("username", username)
		q.Set("start", fmt.Sprint(start))
		q.Set("limit", fmt.Sprint(memberOfPageSize))

		var page groupPage
		err := c.do(ctx, "GET", "/rest/api/user/memberof?"+q.Encode(), nil, &page)
		if err != nil {
			if isRouteNotFound(err) {
				return c.isUserInGroupRPC(ctx, username, groupName)
			}
			return false, err
		}

		for _, g := range page.Results {
			if g.Name == groupName {
				return true, nil
			}
		}

		if len(page.Results) == 0 || page.Size < memberOfPageSize {
			return false, nil
		}
		start += len(page.Results)
	}
}

func (c *Client) isUserInGroupRPC(ctx context.Context, username, groupName string) (bool, error) {
	var groups []string
	if err := c.rpcCall(ctx, "getUserGroups", []any{username}, &groups); err != nil {
		return false, err
	}
	for _, g := range groups {
		if g == groupName {
			return true, nil
		}
	}
	return false, nil
}
