package remote

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

type node struct {
	ID, Name, Address string
	Accounts          []struct{ Name, Username, Alias string } `json:"permed_accounts"`
	Protocols         []struct{ Name string }                  `json:"permed_protocols"`
}

func (c *Client) Assets(ctx context.Context) ([]Asset, error) {
	const path = "perms/users/self/assets/"
	out := []Asset{}
	seen := map[string]bool{}
	for offset := 0; ; {
		var raw json.RawMessage
		if err := c.call(ctx, fmt.Sprintf("%s?limit=100&offset=%d", path, offset), nil, &raw); err != nil {
			return nil, err
		}
		var page struct {
			Count   int
			Results []node
			Next    string
		}
		if raw[0] == '[' {
			if json.Unmarshal(raw, &page.Results) != nil {
				return nil, apiFailure
			}
		} else if json.Unmarshal(raw, &page) != nil || page.Results == nil {
			return nil, apiFailure
		}
		for _, n := range page.Results {
			if !safeID.MatchString(n.ID) || seen[n.ID] {
				return nil, apiFailure
			}
			seen[n.ID] = true
			if n.Accounts == nil {
				var detail node
				if err := c.call(ctx, path+n.ID+"/", nil, &detail); err != nil {
					return nil, err
				}
				if detail.ID != n.ID {
					return nil, apiFailure
				}
				n = detail
			}
			out = append(out, n.sshAssets()...)
		}
		offset += len(page.Results)
		if page.Next == "" && offset >= page.Count {
			return out, nil
		}
		if len(page.Results) == 0 {
			return nil, apiFailure
		}
	}
}

func (n node) sshAssets() []Asset {
	var out []Asset
	sshOK := n.Protocols == nil
	for _, p := range n.Protocols {
		if p.Name == "ssh" {
			sshOK = true
		}
	}
	if !sshOK {
		return nil
	}
	for _, account := range n.Accounts {
		if account.Username == "" || strings.HasPrefix(account.Username, "@") || account.Name == "" {
			continue
		}
		route := account.Alias
		if route == "" {
			route = account.Name
		}
		out = append(out, Asset{ID: n.ID + ":" + account.Name, Name: n.Name, Address: n.Address, Account: account.Username, Route: route, Auth: "api"})
	}
	return out
}

// Check current permissions for this asset without paginating the entire inventory.
func (c *Client) Authorized(ctx context.Context, a Asset) (bool, error) {
	id, _, ok := strings.Cut(a.ID, ":")
	if !ok || !safeID.MatchString(id) {
		return false, invalid
	}
	var detail node
	if err := c.call(ctx, "perms/users/self/assets/"+id+"/", nil, &detail); err != nil {
		return false, err
	}
	if detail.ID != id {
		return false, apiFailure
	}
	for _, x := range detail.sshAssets() {
		if x.ID == a.ID && x.Address == a.Address && x.Account == a.Account {
			return true, nil
		}
	}
	return false, nil
}

type ticket struct {
	Check struct{ Method, URL string } `json:"check_ticket_api"`
}

func (c *Client) token(ctx context.Context, a Asset) (string, string, error) {
	id, name, _ := strings.Cut(a.ID, ":")
	if !safeID.MatchString(id) {
		return "", "", invalid
	}
	account := a.Route
	if account == "" {
		account = a.Account
	}
	// Older inventories stored the display name instead of the API alias.
	if name != "" && account == name {
		var detail node
		if err := c.call(ctx, "perms/users/self/assets/"+id+"/", nil, &detail); err != nil {
			return "", "", err
		}
		if detail.ID != id {
			return "", "", apiFailure
		}
		for _, candidate := range detail.Accounts {
			if candidate.Name == name && candidate.Username == a.Account && candidate.Alias != "" {
				account = candidate.Alias
				break
			}
		}
	}
	data := map[string]string{"asset": id, "account": account, "protocol": "ssh", "connect_method": "ssh"}
	var reply struct {
		ID, Value string
		Active    *bool   `json:"is_active"`
		Info      ticket  `json:"from_ticket_info"`
		Ticket    *string `json:"from_ticket"`
	}
	if err := c.call(ctx, "authentication/connection-token/?create_ticket=1", data, &reply); err != nil {
		return "", "", err
	}
	if reply.Ticket != nil || reply.Active != nil && !*reply.Active || reply.Info.Check.URL != "" {
		if reply.Ticket != nil && reply.Info.Check.URL != "/api/v1/tickets/tickets/"+*reply.Ticket+"/" {
			return "", "", approval
		}
		if err := c.wait(ctx, reply.Info); err != nil {
			return "", "", err
		}
	}
	if !safeID.MatchString(reply.ID) || reply.Value == "" {
		return "", "", apiFailure
	}
	return "JMS-" + reply.ID, reply.Value, nil
}
func (c *Client) wait(ctx context.Context, t ticket) error {
	const prefix = "/api/v1/tickets/tickets/"
	if t.Check.Method != "GET" || !strings.HasPrefix(t.Check.URL, prefix) || !safeID.MatchString(strings.TrimSuffix(strings.TrimPrefix(t.Check.URL, prefix), "/")) {
		return approval
	}
	if _, err := prompt(ctx, "pending_approval"); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Minute)
	defer cancel()
	for {
		var reply struct{ State json.RawMessage }
		if err := c.call(ctx, strings.TrimPrefix(t.Check.URL, "/api/v1/"), nil, &reply); err != nil {
			return err
		}
		var state string
		if json.Unmarshal(reply.State, &state) != nil {
			var labeled struct{ Value string }
			_ = json.Unmarshal(reply.State, &labeled)
			state = labeled.Value
		}
		switch state {
		case "approved":
			_, err := prompt(ctx, "approved")
			return err
		case "closed", "rejected", "cancelled":
			return denied
		case "pending":
		default:
			return approval
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(3 * time.Second):
		}
	}
}
