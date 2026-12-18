package driveapi

type Usage struct {
	Units int64
	Bytes int64
}

func (c *Client) TakeUsage() Usage {
	return Usage{Units: c.t.units.Swap(0), Bytes: c.t.bytes.Swap(0)}
}
