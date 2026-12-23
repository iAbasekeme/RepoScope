package github

import (
	"context"
	"net/url"
)

// GetRepo fetches repository metadata (GET /repos/{owner}/{repo}).
func (c *Client) GetRepo(ctx context.Context, owner, name string) (*Repo, error) {
	var r Repo
	path := "repos/" + url.PathEscape(owner) + "/" + url.PathEscape(name)
	if err := c.get(ctx, path, nil, &r); err != nil {
		return nil, err
	}
	return &r, nil
}
