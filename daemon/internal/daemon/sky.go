package daemon

// One share, initiated by the local picker. No listening port,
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
	gestures skyGestures
	task     *skyLocalTask
	ctx      context.Context
	watch    bool
	sampled  time.Time
	mu       sync.Mutex
	input    skyInput
	frame    uint32
	pending  *skyRequest
	deadline time.Time
	shell    *ipc.Conn
	cancel   context.CancelFunc
	ticket   string
	conn     *websocket.Conn
}
type skyReply struct {
	Gestures skyGestures `json:"gestures,omitempty"`
	Task     bool        `json:"task,omitempty"`
	TaskID   string      `json:"task_id,omitempty"`
	Reason   string      `json:"reason,omitempty"`
	Watch    bool        `json:"watch,omitempty"`
	// Both fields come exclusively from the local picker and confirmation.
	Display   *skyDisplay `json:"display,omitempty"`
	Approve   bool        `json:"approve,omitempty"`
	Ticket    string      `json:"ticket"`
	ID        uint32      `json:"id"`
	OK        bool        `json:"ok"`
	JPEG      []byte      `json:"jpeg,omitempty"`
	Companion string      `json:"companion,omitempty"`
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
		existing.resolve(&p)
		if err := sendSkyReply(existing.ctx, existing.conn, p); err != nil {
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
	// The OS can prompt for Accessibility access. Do this before starting
	// the socket handshake clock.
	var input skyInput
	if p.Task && (p.Display == nil || p.Watch) {
		return nil, ipc.Errorf("sky_unsupported", "invalid task grant")
	}
	if p.Display != nil {
		input = openSkyInput(*p.Display)
		if input == nil {
			return nil, ipc.Errorf("sky_unsupported", "control unavailable on this display")
		}
	}
	dial, done := context.WithTimeout(ctx, 10*time.Second)
	defer done()
	conn, _, err := websocket.Dial(dial, endpoint, &websocket.DialOptions{HTTPHeader: client.Header()})
	if err != nil {
		if input != nil {
			input.close()
		}
		return nil, ipc.Errorf("sky_unavailable", "could not connect")
	}
	conn.SetReadLimit(2048)
	gestures := skyGestures{Path: p.Gestures.Path && input == nil}
	if driver, ok := input.(interface{ gestures(skyGestures) skyGestures }); ok && p.Task {
		gestures = driver.gestures(p.Gestures)
	}
	if wsjson.Write(dial, conn, map[string]any{"version": 1, "ticket": p.Ticket, "control": input != nil && !p.Task, "live": true, "watch": p.Watch, "task": p.Task, "gestures": gestures}) != nil {
		if input != nil {
			input.close()
		}
		conn.CloseNow()
		return nil, ipc.Errorf("sky_unavailable", "handshake failed")
	}
	run, cancel := context.WithCancel(ctx)
	session := &skyConnection{gestures: gestures, ctx: run, input: input, shell: c, ticket: p.Ticket, conn: conn, cancel: cancel, watch: p.Watch}
	if p.Task {
		session.task = &skyLocalTask{}
	}
	l.mu.Lock()
	if l.active != nil {
		l.mu.Unlock()
		cancel()
		if input != nil {
			input.close()
		}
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
	reply := map[string]any{"id": p.ID, "ok": p.OK}
	if !p.OK {
		switch p.Reason {
		case "prepare", "focus", "stale", "moved", "changed", "guard", "cancel":
			reply["reason"] = p.Reason
		}
	}
	return wsjson.Write(write, conn, reply)
}

func (l *skyLink) run(ctx context.Context, s *skyConnection) {
	defer func() {
		l.stop(s)
		s.mu.Lock()
		if s.input != nil {
			s.input.close()
		}
		s.mu.Unlock()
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
		var r skyRequest
		read, cancel := context.WithTimeout(ctx, 55*time.Second)
		err := wsjson.Read(read, s.conn, &r)
		cancel()
		if err != nil {
			return
		}
		switch r.Type {
		case "pong", "ready":
			continue
		case "start_task", "sample", "prime", "cancel", "capture", "crop", "mark", "click", "scroll_down", "scroll_up", "right_click", "drag", "find", "type_search":
			if r.ID == 0 || r.X < 0 || r.X > 1 || r.Y < 0 || r.Y > 1 {
				return
			}
			// A task cancel ends this one-use share. Interrupt even an in-flight
			// drag, without waiting behind the driver's mutex.
			if r.Type == "cancel" && s.task != nil {
				return
			}
			if !s.accept(r) {
				if r.Type == "cancel" || r.Type == "prime" {
					continue
				}
				code := "stale"
				if r.Type == "capture" {
					code = "prepare"
				} else if r.Type == "click" || r.Type == "scroll_down" || r.Type == "scroll_up" || r.Type == "drag" || r.Type == "right_click" || r.Type == "find" || r.Type == "type_search" {
					code = "focus"
				}
				if sendSkyReply(ctx, s.conn, skyReply{ID: r.ID, Reason: code}) != nil {
					return
				}
				continue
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

// Display bounds are native desktop units provided locally, never transmitted.
// The wire can request a preview, but has no message for approving one.
type skyDisplay struct {
	X, Y, Width, Height int
	ID                  uint32
}

type skyGestures struct {
	Path   bool `json:"path,omitempty"`
	Right  bool `json:"right_click,omitempty"`
	Drag   bool `json:"drag,omitempty"`
	Find   bool `json:"find,omitempty"`
	Search bool `json:"type_search,omitempty"`
}

type skyEnd struct {
	X *float64 `json:"x"`
	Y *float64 `json:"y"`
}

func (e *skyEnd) valid(x, y float64) bool {
	return e != nil && e.X != nil && e.Y != nil && *e.X >= 0 && *e.X <= 1 && *e.Y >= 0 && *e.Y <= 1 && (*e.X != x || *e.Y != y)
}

type skyRequest struct {
	Text     string  `json:"text,omitempty"`
	End      *skyEnd `json:"end,omitempty"`
	TaskID   string  `json:"task_id,omitempty"`
	Goal     string  `json:"goal,omitempty"`
	Step     int     `json:"step,omitempty"`
	Force    bool    `json:"force,omitempty"`
	Verified bool    `json:"verified,omitempty"`
	Type     string  `json:"type"`
	Ticket   string  `json:"ticket"`
	ID       uint32  `json:"id"`
	Frame    uint32  `json:"frame"`
	Warm     bool    `json:"warm"`
	Prepare  bool    `json:"prepare"`
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
}

type skyInput interface {
	arm() bool
	preview(skyRequest) bool
	apply(context.Context, skyRequest) bool
	close()
}

func (s *skyConnection) accept(r skyRequest) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.ctx.Err() != nil || r.ID == 0 || (r.ID >= 1<<31) != (r.Type == "sample") {
		return false
	}
	if (r.Type == "type_search") != (r.Text != "") {
		return false
	}
	switch r.Type {
	case "find", "type_search":
		if s.task == nil || r.End != nil || r.Type == "find" && !s.gestures.Find || r.Type == "type_search" && !s.gestures.Search {
			return false
		}
	case "drag":
		if s.task == nil || !s.gestures.Drag || !r.End.valid(r.X, r.Y) {
			return false
		}
	case "right_click":
		if s.task == nil || !s.gestures.Right || r.End != nil {
			return false
		}
	default:
		if r.End != nil && (!s.gestures.Path || r.Type != "mark" || !r.Warm || !r.End.valid(r.X, r.Y)) {
			return false
		}
	}
	if s.task != nil {
		if !s.task.accept(s, r) {
			return false
		}
	} else if r.TaskID != "" || r.Goal != "" || r.Step != 0 || r.Type == "start_task" {
		return false
	}
	switch r.Type {
	case "start_task":
		s.pending = &r
		s.deadline = time.Now().Add(time.Minute)
		return true
	case "sample":
		// Isolate samples from the one-shot frame and any preview. Allow
		// some jitter on the server's one-second schedule.
		if !s.watch || s.pending != nil || r.Prepare || r.Verified || time.Since(s.sampled) < 850*time.Millisecond {
			return false
		}
		s.sampled = time.Now()
		return true
	case "prime":
		return s.pending == nil && !r.Prepare
	case "cancel":
		if s.pending == nil || r.ID != s.pending.ID {
			return false
		}
		s.pending = nil
		return true
	case "capture":
		s.pending = nil
		s.frame = 0
		if r.Prepare {
			if s.input == nil || !s.input.arm() {
				return false
			}
			if s.task != nil && !s.task.sameForeground(s.input) {
				return false
			}
			s.frame = r.ID
			s.deadline = time.Now().Add(25 * time.Second)
		}
		return true
	case "crop":
		return true
	case "mark":
		s.frame = 0
		s.pending = nil
		return true
	case "click", "scroll_up", "scroll_down", "drag", "right_click", "find", "type_search":
		// Older servers used per-action approval and could skip target verification.
		if !r.Verified || s.input == nil || s.frame == 0 || s.frame != r.Frame || time.Now().After(s.deadline) {
			return false
		}
		s.frame = 0
		if !s.input.preview(r) {
			return false
		}
		s.pending = &r
		s.deadline = minTime(s.deadline, time.Now().Add(13*time.Second))
		return true
	default:
		return false
	}
}

func minTime(a, b time.Time) time.Time {
	if a.Before(b) {
		return a
	}
	return b
}

func (s *skyConnection) resolve(p *skyReply) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.task != nil && p.ID != 0 && p.ID == s.task.after && len(p.JPEG) > 0 {
		s.task.observed = s.task.sent
		s.task.after = 0
	}
	r := s.pending
	if r == nil || p.ID != r.ID {
		if p.Approve {
			p.OK = false
		}
		return
	}
	s.pending = nil
	p.JPEG = nil
	if r.Type == "start_task" {
		p.OK = s.task != nil && p.Approve && s.ctx.Err() == nil && time.Now().Before(s.deadline) && p.TaskID == r.TaskID
		if p.OK {
			s.task.until = time.Now().Add(30 * time.Second)
		}
		return
	}
	if s.task != nil && (time.Now().After(s.task.until) || p.TaskID != s.task.id || r.Step != s.task.sent+1) {
		p.OK = false
		p.Reason = "guard"
		return
	}
	deadline := s.deadline
	if s.task != nil {
		deadline = minTime(deadline, s.task.until)
	}
	ctx, cancel := context.WithDeadline(s.ctx, deadline)
	defer cancel()
	p.OK = p.Approve && ctx.Err() == nil && s.input.apply(ctx, *r)
	if s.task != nil {
		if p.OK {
			s.task.sent++
		} else {
			s.task.until = time.Time{}
		}
	}
	if p.Approve && !p.OK {
		p.Reason = "guard"
	}
}
