package main

// One authenticated Effect RPC exchange, shared by usage and v2 commands.
import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/coder/websocket"
)

func (c *client) rpc(tag string, payload, out any) error {
	if err := c.ensureProtocol(); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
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
		// Dial errors can include the single-use ticket in the URL.
		if response != nil {
			return &httpError{status: response.StatusCode, body: "WebSocket connection refused"}
		}
		return fmt.Errorf("T3 WebSocket: %s", strings.ReplaceAll(err.Error(), url.QueryEscape(t.Ticket), "[redacted]"))
	}
	defer ws.CloseNow()
	ws.SetReadLimit(32 << 20) // the config carries every model list: ~1 MB
	req, err := json.Marshal(map[string]any{"_tag": "Request", "id": "1", "tag": tag, "payload": payload, "headers": []any{}})
	if err != nil {
		return err
	}
	if err := ws.Write(ctx, websocket.MessageText, req); err != nil {
		return err
	}
	for {
		_, b, err := ws.Read(ctx)
		if err != nil {
			return err
		}
		var m struct {
			Tag       string `json:"_tag"`
			RequestID string `json:"requestId"`
			Exit      struct {
				Tag   string          `json:"_tag"`
				Value json.RawMessage `json:"value"`
				Cause json.RawMessage `json:"cause"`
			} `json:"exit"`
		}
		if json.Unmarshal(b, &m) != nil || m.Tag != "Exit" || m.RequestID != "1" {
			continue // pings and anything else
		}
		ws.Close(websocket.StatusNormalClosure, "")
		if m.Exit.Tag != "Success" {
			return fmt.Errorf("T3 %s: %s", tag, clip(string(m.Exit.Cause), 200))
		}
		if out == nil {
			return nil
		}
		return json.Unmarshal(m.Exit.Value, out)
	}
}
