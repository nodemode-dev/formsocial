package agentrun

import (
	"context"
	"encoding/json"

	"github.com/coder/websocket"
)

func Attach(ctx context.Context, c *websocket.Conn, sess *Session) {
	defer c.CloseNow()
	c.SetReadLimit(1 << 20)
	ch, backlog, alive := sess.Attach()
	defer sess.Detach(ch)
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	if c.Write(ctx, websocket.MessageBinary, backlog) != nil {
		return
	}
	exit := []byte(`{"type":"exit"}`)
	if !alive {
		_ = c.Write(ctx, websocket.MessageText, exit)
	}
	go func() {
		defer cancel()
		for data := range ch {
			if c.Write(ctx, websocket.MessageBinary, data) != nil {
				return
			}
		}
		_ = c.Write(ctx, websocket.MessageText, exit)
	}()
	for {
		_, raw, err := c.Read(ctx)
		if err != nil {
			return
		}
		var msg struct {
			Type string `json:"type"`
			Data string `json:"data"`
			Cols int    `json:"cols"`
			Rows int    `json:"rows"`
		}
		if json.Unmarshal(raw, &msg) != nil {
			continue
		}
		switch msg.Type {
		case "input":
			sess.Write([]byte(msg.Data))
		case "resize":
			sess.Resize(msg.Cols, msg.Rows)
		}
	}
}
