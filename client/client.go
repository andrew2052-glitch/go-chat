package client

import "andrewka/chat/message"

type Addr string

type Client struct {
	Addr       Addr
	name       Name
	InMsg      chan message.Msg
	Disconnect func()
}

func New(addr Addr, name Name, disconnect func()) *Client {
	// Reserve room for the online count and a full history before live traffic.
	return &Client{Addr: addr, name: name, InMsg: make(chan message.Msg, 2*message.HistorySize+1), Disconnect: disconnect}
}

func (c *Client) Fullname() string {
	return string(c.name) + "@" + string(c.Addr)
}
