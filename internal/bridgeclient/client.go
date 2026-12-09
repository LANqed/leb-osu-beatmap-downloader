package bridgeclient

import (
	"context"
	"encoding/json"
	"log"
	"net/url"
	"sync"
	"time"

	"github.com/gorilla/websocket"
)

type IncomingEvent struct {
	Type     string `json:"type"`
	Origin   int64  `json:"origin"`
	Username string `json:"username"`
	Message  string `json:"message"`
	SendType int    `json:"sendType"`
	Deleted  bool   `json:"deleted"`
	ClientID string `json:"clientId"`
}

type EventHandler func(ev IncomingEvent)
type StatusHandler func(status string, clientID string)

type Client struct {
	mu        sync.RWMutex
	bridgeURL string
	token     string
	reconnect chan struct{}
}

func New(bridgeURL, token string) *Client {
	return &Client{
		bridgeURL: bridgeURL,
		token:     token,
		reconnect: make(chan struct{}, 1),
	}
}

func (c *Client) UpdateEndpoint(bridgeURL, token string) {
	c.mu.Lock()
	c.bridgeURL = bridgeURL
	c.token = token
	c.mu.Unlock()
	c.TriggerReconnect()
}

func (c *Client) TriggerReconnect() {
	select {
	case c.reconnect <- struct{}{}:
	default:
	}
}

// Run connects to the LAPLACE Event Bridge and dispatches events until ctx is cancelled.
func (c *Client) Run(ctx context.Context, handler EventHandler, onStatus StatusHandler) {
	backoff := 3 * time.Second
	const maxBackoff = 60 * time.Second
	attempt := 0

	for {
		if ctx.Err() != nil {
			if onStatus != nil {
				onStatus("disconnected", "")
			}
			return
		}

		if attempt == 0 {
			if onStatus != nil {
				onStatus("connecting", "")
			}
		} else if onStatus != nil {
			onStatus("reconnecting", "")
		}

		connCtx, cancelConn := context.WithCancel(ctx)
		go func() {
			select {
			case <-c.reconnect:
				cancelConn()
			case <-connCtx.Done():
			}
		}()

		connectedAt := time.Now()
		err := c.connectAndRead(connCtx, handler, onStatus)
		cancelConn()

		if ctx.Err() != nil {
			if onStatus != nil {
				onStatus("disconnected", "")
			}
			return
		}

		// Reset backoff if the connection stayed healthy or a manual reconnect was requested.
		if time.Since(connectedAt) > 10*time.Second {
			backoff = 3 * time.Second
			attempt = 0
		} else {
			attempt++
		}

		if err != nil {
			log.Printf("[bridge] Disconnected (%v), reconnecting in %s...", err, backoff)
		} else {
			log.Printf("[bridge] Disconnected, reconnecting in %s...", backoff)
		}

		if onStatus != nil {
			onStatus("reconnecting", "")
		}

		select {
		case <-ctx.Done():
			if onStatus != nil {
				onStatus("disconnected", "")
			}
			return
		case <-c.reconnect:
			backoff = 3 * time.Second
			attempt = 0
		case <-time.After(backoff):
			backoff = time.Duration(float64(backoff) * 1.5)
			if backoff > maxBackoff {
				backoff = maxBackoff
			}
		}
	}
}

func (c *Client) connectAndRead(ctx context.Context, handler EventHandler, onStatus StatusHandler) error {
	dialURL, err := c.buildDialURL()
	if err != nil {
		return err
	}

	dialer := websocket.Dialer{
		HandshakeTimeout: 10 * time.Second,
	}
	conn, _, err := dialer.DialContext(ctx, dialURL, nil)
	if err != nil {
		return err
	}
	defer conn.Close()

	done := make(chan struct{})
	defer close(done)
	go func() {
		select {
		case <-ctx.Done():
			_ = conn.WriteControl(
				websocket.CloseMessage,
				websocket.FormatCloseMessage(websocket.CloseNormalClosure, ""),
				time.Now().Add(2*time.Second),
			)
			_ = conn.Close()
		case <-done:
		}
	}()

	for {
		_, payload, err := conn.ReadMessage()
		if err != nil {
			return err
		}

		var ev IncomingEvent
		if err := json.Unmarshal(payload, &ev); err != nil {
			continue
		}

		if ev.Type == "established" {
			log.Printf("[bridge] Connected (clientId=%s)", ev.ClientID)
			if onStatus != nil {
				onStatus("connected", ev.ClientID)
			}
			continue
		}

		handler(ev)
	}
}

func (c *Client) buildDialURL() (string, error) {
	c.mu.RLock()
	rawURL := c.bridgeURL
	token := c.token
	c.mu.RUnlock()

	u, err := url.Parse(rawURL)
	if err != nil {
		return "", err
	}
	if token != "" {
		q := u.Query()
		if q.Get("token") == "" {
			q.Set("token", token)
		}
		u.RawQuery = q.Encode()
	}
	return u.String(), nil
}
