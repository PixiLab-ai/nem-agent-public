package daemon

import (
	"context"
	"encoding/binary"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/PixiLab-ai/nem-agent/daemon/internal/api"
	"github.com/PixiLab-ai/nem-agent/daemon/internal/config"
	"github.com/PixiLab-ai/nem-agent/daemon/internal/ipc"
	"github.com/coder/websocket"
	"github.com/coder/websocket/wsjson"
)

func TestSkyBridge(t *testing.T) {
	const ticket = "5929ec04-3417-484a-a924-1931c9a0ab02"
	const companion = "21a6a338-35a1-4137-a269-b2c2277aa2c1"
	verified := make(chan bool, 1)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test" || r.URL.Path != api.Prefix+"/companions/"+companion+"/sky/ws" {
			t.Error("wrong endpoint or key")
			return
		}
		conn, err := websocket.Accept(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer conn.CloseNow()
		ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
		defer cancel()
		var hello struct {
			Live    bool
			Ticket  string
			Version int
		}
		if wsjson.Read(ctx, conn, &hello) != nil || hello.Ticket != ticket || hello.Version != 1 || !hello.Live {
			t.Error("bad handshake")
			return
		}
		conn.SetReadLimit(600 << 10)
		wsjson.Write(ctx, conn, map[string]any{"type": "capture", "id": 317})
		kind, b, err := conn.Read(ctx)
		if err != nil || kind != websocket.MessageBinary || len(b) != 4+512<<10 || binary.BigEndian.Uint32(b) != 317 {
			t.Error("bad image", len(b), err)
			return
		}
		wsjson.Write(ctx, conn, map[string]any{"type": "mark", "id": 318, "frame": 317, "x": .3, "y": .7})
		var ack struct {
			ID int
			OK bool
		}
		verified <- wsjson.Read(ctx, conn, &ack) == nil && ack.ID == 318 && ack.OK
		// The read-only client must refuse every other operation.
		wsjson.Write(ctx, conn, map[string]any{"type": "invalid", "id": 319})
		conn.Read(ctx)
	}))
	defer server.Close()
	sh, _, keys := startDaemon(t, server)
	defer sh.conn.Close()
	if err := keys.Set(config.Account(server.URL), "test"); err != nil {
		t.Fatal(err)
	}
	if res := sh.call(t, "sky.open", skyReply{Ticket: ticket, Companion: companion}); res.Error != nil {
		t.Fatal(res.Error)
	}
	wait := func(kind string) map[string]any {
		event := sh.waitEvent(t, kind, func(ev ipc.Event) bool { return ev.Event == "sky" })
		m := event.Data.(map[string]any)
		if m["type"] != kind || m["ticket"] != ticket {
			t.Fatal(m)
		}
		return m
	}
	wait("capture")
	if res := sh.call(t, "sky.reply", skyReply{Ticket: ticket, ID: 317, JPEG: make([]byte, 512<<10)}); res.Error != nil {
		t.Fatal(res.Error)
	}
	mark := wait("mark")
	if mark["x"] != .3 || mark["y"] != .7 || mark["frame"] != float64(317) {
		t.Fatal(mark)
	}
	if res := sh.call(t, "sky.reply", skyReply{Ticket: ticket, ID: 318, OK: true}); res.Error != nil {
		t.Fatal(res.Error)
	}
	wait("end")
	if !<-verified {
		t.Fatal("missing mark acknowledgement")
	}
}
