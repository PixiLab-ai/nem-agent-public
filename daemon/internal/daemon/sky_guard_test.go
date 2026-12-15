package daemon

import (
	"context"
	"testing"
	"time"
)

type skyFake struct {
	focus  skyFocus
	posted int
}

func (p *skyFake) sample(int, int) (skyFocus, bool) { return p.focus, true }
func (p *skyFake) post(ctx context.Context, op string, x, y int, f skyFocus) bool {
	if op != "click" || x != -1200 || y != 570 {
		return false
	}
	p.posted++
	return true
}
func TestSkyLocalGrant(t *testing.T) {
	for _, test := range []string{"before", "unverified", "off", "withdrawn", "wrong frame", "decline", "approved", "expired", "focus", "window", "mouse", "stop"} {
		t.Run(test, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			fake := &skyFake{focus: skyFocus{3, 5, "test", 9}}
			s := skyConnection{ctx: ctx}
			if test != "off" {
				s.input = &skyGuard{platform: fake, d: skyDisplay{X: -1600, Y: 120, Width: 1600, Height: 900}}
			}
			ok := s.accept(skyRequest{ID: 1, Type: "capture", Prepare: true})
			if test == "off" {
				if ok {
					t.Fatal("session armed")
				}
				return
			}
			if !ok {
				t.Fatal("did not arm")
			}
			r := skyRequest{Type: "click", Verified: test != "unverified", ID: 2, Frame: 1, X: .25, Y: .5}
			if test == "unverified" {
				if s.accept(r) || s.pending != nil {
					t.Fatal("accepted unverified target")
				}
				return
			}
			if test == "wrong frame" {
				r.Frame++
				if s.accept(r) {
					t.Fatal("accepted wrong frame")
				}
				return
			}
			if test == "before" {
				fake.focus.x += 27
			}
			if !s.accept(r) || fake.posted != 0 {
				t.Fatal("preview")
			}
			switch test {
			case "withdrawn":
				if s.accept(skyRequest{ID: 99, Type: "cancel"}) || !s.accept(skyRequest{ID: r.ID, Type: "cancel"}) || s.pending != nil {
					t.Fatal("withdrawal must match the pending request")
				}
			case "expired":
				s.deadline = time.Now().Add(-time.Second)
			case "focus":
				fake.focus.front = "other"
			case "window":
				fake.focus.target++
			case "mouse":
				fake.focus.x++
			case "stop":
				cancel()
			}
			p := skyReply{ID: r.ID, OK: true, Approve: test != "decline"}
			s.resolve(&p)
			want := 0
			if test == "approved" || test == "before" {
				want = 1
			}
			if p.OK != (want == 1) || fake.posted != want {
				t.Fatal("wrong outcome", p.OK, fake.posted)
			}
			s.resolve(&p)
			if fake.posted != want || s.accept(r) {
				t.Fatal("replayed action")
			}
		})
	}
}
