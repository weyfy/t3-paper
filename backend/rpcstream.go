package main

// A long-lived Effect RPC stream (terminal.attach, subscribeVcsStatus, git.runStackedAction):
// one WebSocket per stream; every Chunk is acknowledged and each of its values handed to onValue.
import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"

	"github.com/coder/websocket"
)

// stream runs until the server ends the stream (nil on Success), ctx is cancelled (ctx.Err()),
// the connection fails, or onValue returns an error (that error).
func (c *client) stream(ctx context.Context, tag string, payload any, onValue func(json.RawMessage) error) error {
	if err := c.ensureProtocol(); err != nil {
		return err
	}
	var t struct {
		Ticket string `json:"ticket"`
	}
	if err := c.do("POST", "/api/auth/websocket-ticket", nil, &t); err != nil {
		return err
	}
	wsURL := "ws" + strings.TrimPrefix(c.base, "http") + "/ws?wsTicket=" + url.QueryEscape(t.Ticket)
	if c.protocol.Load() == 2 {
		wsURL += "&orchestrationProtocol=2"
	}
	ws, response, err := websocket.Dial(ctx, wsURL,
		&websocket.DialOptions{CompressionMode: websocket.CompressionContextTakeover})
	if err != nil {
		if response != nil {
			return &httpError{status: response.StatusCode, body: "WebSocket connection refused"}
		}
		return fmt.Errorf("T3 WebSocket: %s", strings.ReplaceAll(err.Error(), url.QueryEscape(t.Ticket), "[redacted]"))
	}
	defer ws.CloseNow()
	ws.SetReadLimit(32 << 20)
	send := func(v any) error {
		b, err := json.Marshal(v)
		if err != nil {
			return err
		}
		return ws.Write(ctx, websocket.MessageText, b)
	}
	if err := send(map[string]any{"_tag": "Request", "id": "1", "tag": tag, "payload": payload, "headers": []any{}}); err != nil {
		return err
	}
	for {
		_, b, err := ws.Read(ctx)
		if err != nil {
			if ctx.Err() != nil {
				return ctx.Err()
			}
			return err
		}
		var m struct {
			Tag       string            `json:"_tag"`
			RequestID string            `json:"requestId"`
			Values    []json.RawMessage `json:"values"`
			Exit      struct {
				Tag   string          `json:"_tag"`
				Cause json.RawMessage `json:"cause"`
			} `json:"exit"`
		}
		if json.Unmarshal(b, &m) != nil {
			continue
		}
		switch m.Tag {
		case "Ping":
			if err := send(map[string]any{"_tag": "Pong"}); err != nil {
				return err
			}
		case "Chunk":
			if m.RequestID != "1" {
				continue
			}
			if err := send(map[string]any{"_tag": "Ack", "requestId": "1"}); err != nil {
				return err
			}
			for _, v := range m.Values {
				if err := onValue(v); err != nil {
					return err
				}
			}
		case "Exit":
			if m.RequestID != "1" {
				continue
			}
			ws.Close(websocket.StatusNormalClosure, "")
			if m.Exit.Tag != "Success" {
				return fmt.Errorf("T3 %s: %s", tag, clip(string(m.Exit.Cause), 200))
			}
			return nil
		}
	}
}
