package client

import "andrewka/chat/internal/user"

type Addr string

type Client struct {
	addr       Addr
	name       user.Name
	disconnect func()
}

func New(addr Addr, name user.Name, disconnect func()) *Client {
	return &Client{addr: addr, name: name, disconnect: disconnect}
}

func (c *Client) Fullname() string {
	return string(c.name) + "@" + string(c.addr)
}

func (c *Client) Disconnect() {
	c.disconnect()
}
