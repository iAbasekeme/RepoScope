package github

import (
	"context"
	"time"
)

type rawRate struct {
	Limit     int   `json:"limit"`
	Remaining int   `json:"remaining"`
	Used      int   `json:"used"`
	Reset     int64 `json:"reset"`
}

func (r rawRate) toRateLimit(resource string) RateLimit {
	return RateLimit{
		Resource:  resource,
		Limit:     r.Limit,
		Remaining: r.Remaining,
		Used:      r.Used,
		Reset:     time.Unix(r.Reset, 0),
	}
}

// GetRateLimit returns the current quota (GET /rate_limit).
// This endpoint does not count against the quota.
func (c *Client) GetRateLimit(ctx context.Context) (*RateLimits, error) {
	var res struct {
		Resources struct {
			Core   rawRate `json:"core"`
			Search rawRate `json:"search"`
		} `json:"resources"`
	}
	if err := c.get(ctx, "rate_limit", nil, &res); err != nil {
		return nil, err
	}
	return &RateLimits{
		Core:   res.Resources.Core.toRateLimit("core"),
		Search: res.Resources.Search.toRateLimit("search"),
	}, nil
}
