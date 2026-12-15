package daemon

// One read-only share, initiated by the local picker. No listening port,
// automatic reconnect, persisted ticket, or access to the folder sync.
import (
	"context"
	"encoding/binary"
	"encoding/json"
	"regexp"
	"sync"
	"time"

	"github.com/PixiLab-ai/nem-agent/daemon/internal/ipc"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

var skyUUID = regexp.MustCompile("^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$")

type skyLink struct {
	mu     sync.Mutex
	active *skyConnection
}
type skyConnection struct {
	shell  *ipc.Conn
	cancel context.CancelFunc
	ticket string
	conn   *websocket.Conn
}
type skyReply struct {
	Ticket    string `json:"ticket"`
	ID        uint32 `json:"id"`
	OK        bool   `json:"ok"`
	JPEG      []byte `json:"jpeg,omitempty"`
	Companion string `json:"companion,omitempty"`
}

func (l *skyLink) stop(s *skyConnection) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.active != nil && (s == nil || l.active == s) {
		l.active.cancel()
		l.active = nil
	}
}

func (d *Daemon) skyIPC(ctx context.Context, c *ipc.Conn, method string, raw json.RawMessage) (any, error) {
	var p skyReply
	if json.Unmarshal(raw, &p) != nil || !skyUUID.MatchString(p.Ticket) || c == nil {
		return nil, ipc.Errorf("invalid_params", "invalid share")
	}
	l := &d.sky
	l.mu.Lock()
	existing := l.active
	if method != "sky.open" {
		l.mu.Unlock()
		if existing == nil || existing.shell != c || existing.ticket != p.Ticket {
			return nil, ipc.Errorf("sky_closed", "sharing ended")
		}
		if method == "sky.stop" {
			l.stop(existing)
			return true, nil
		}
		if err := sendSkyReply(ctx, existing.conn, p); err != nil {
			l.stop(existing)
			return nil, ipc.Errorf("sky_closed", "reply failed")
		}
		return true, nil
	}
	if existing != nil || !skyUUID.MatchString(p.Companion) {
		l.mu.Unlock()
		return nil, ipc.Errorf("sky_busy", "cannot open share")
	}
	l.mu.Unlock()

	client, _, err := d.client()
	if err != nil {
		return nil, err
	}
	endpoint, err := client.SkyURL(p.Companion)
	if err != nil {
		return nil, ipc.Errorf("sky_unavailable", "invalid site")
	}
	dial, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	conn, _, err := websocket.Dial(dial, endpoint, &websocket.DialOptions{HTTPHeader: client.Header()})
	if err != nil {
		return nil, ipc.Errorf("sky_unavailable", "could not connect")
	}
	conn.SetReadLimit(2048)
	if wsjson.Write(dial, conn, map[string]any{"version": 1, "ticket": p.Ticket}) != nil {
		conn.CloseNow()
		return nil, ipc.Errorf("sky_unavailable", "handshake failed")
	}
	run, cancel := context.WithCancel(ctx)
	session := &skyConnection{shell: c, ticket: p.Ticket, conn: conn, cancel: cancel}
	l.mu.Lock()
	if l.active != nil {
		l.mu.Unlock()
		cancel()
		conn.CloseNow()
		return nil, ipc.Errorf("sky_busy", "already sharing")
	}
	l.active = session
	l.mu.Unlock()
	go l.run(run, session)
	return true, nil
}

func sendSkyReply(ctx context.Context, conn *websocket.Conn, p skyReply) error {
	write, cancel := context.WithTimeout(ctx, 4*time.Second)
	defer cancel()
	if p.ID == 0 || len(p.JPEG) > 512<<10 {
		return ipc.Errorf("sky_invalid", "bad frame")
	}
	if len(p.JPEG) > 0 {
		return conn.Write(write, websocket.MessageBinary, append(binary.BigEndian.AppendUint32(nil, p.ID), p.JPEG...))
	}
	return wsjson.Write(write, conn, map[string]any{"id": p.ID, "ok": p.OK})
}

func (l *skyLink) run(ctx context.Context, s *skyConnection) {
	defer func() {
		l.stop(s)
		s.conn.CloseNow()
		s.shell.Push(ipc.Event{Event: "sky", Data: map[string]string{"ticket": s.ticket, "type": "end"}})
	}()
	go func() {
		ticker := time.NewTicker(20 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				wait, cancel := context.WithTimeout(ctx, 5*time.Second)
				err := s.conn.Write(wait, websocket.MessageText, []byte("ping"))
				cancel()
				if err != nil {
					s.cancel()
					return
				}
			}
		}
	}()
	for {
		var r struct {
			Type   string  `json:"type"`
			Ticket string  `json:"ticket"`
			ID     uint32  `json:"id"`
			Frame  uint32  `json:"frame"`
			X      float64 `json:"x"`
			Y      float64 `json:"y"`
		}
		read, cancel := context.WithTimeout(ctx, 55*time.Second)
		err := wsjson.Read(read, s.conn, &r)
		cancel()
		if err != nil {
			return
		}
		switch r.Type {
		case "pong", "ready":
			continue
		case "capture", "crop", "mark":
			if r.ID == 0 || r.X < 0 || r.X > 1 || r.Y < 0 || r.Y > 1 {
				return
			}
			r.Ticket = s.ticket
			if s.shell.Push(ipc.Event{Event: "sky", Data: r}) != nil {
				return
			}
		default:
			return
		}
	}
}
