package driveapi

import (
	"context"
	"fmt"

	"google.golang.org/api/drive/v3"
)

type Quota struct {
	Limit int64
	Usage int64
}

type Account struct {
	Quota Quota
	Email string
}

func (c *Client) Account(ctx context.Context) (Account, error) {
	a, err := get(ctx, c.t, costOther, func() (*drive.About, error) {
		return c.t.svc.About.Get().Fields("storageQuota(limit,usage)," +
			"user(emailAddress)").Context(ctx).Do()
	})
	if err != nil {
		return Account{}, fmt.Errorf("about: %w", err)
	}
	var out Account
	if a.StorageQuota != nil {
		q := a.StorageQuota
		out.Quota = Quota{Limit: q.Limit, Usage: q.Usage}
	}
	if a.User != nil {
		out.Email = a.User.EmailAddress
	}
	return out, nil
}
