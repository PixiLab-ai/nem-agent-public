package daemon

import (
	"context"
	"testing"
	"time"
)

func TestSkyTaskGestureConsent(t *testing.T) {
	for _, test := range []string{"drag", "right_click", "find", "type_search", "mark"} {
		g := skyGestures{Drag: true, Right: true, Find: true, Search: true, Path: true}
		x, y := .7, .45
		r := skyRequest{Type: test, ID: 4, Frame: 3, TaskID: "trial", Step: 1, X: .4, Y: .8, Verified: true}
		if test == "drag" || test == "mark" {
			r.End = &skyEnd{X: &x, Y: &y}
		}
		if test == "mark" {
			r.TaskID = ""
			r.Warm = true
			r.Step = 0
		}
		if test == "type_search" {
			r.Text = "Café Été"
		}
		makeSession := func(allow bool) *skyConnection {
			fake := &skyFake{focus: skyFocus{3, 5, "test", 9}}
			s := &skyConnection{ctx: context.Background(), frame: 3, deadline: time.Now().Add(time.Second), input: &skyGuard{platform: fake, d: skyDisplay{Width: 900, Height: 900}, start: fake.focus}}
			if test != "mark" {
				s.task = &skyLocalTask{id: "trial", goal: `Find "Café Été"`, until: time.Now().Add(time.Second)}
			}
			if allow {
				s.gestures = g
			}
			return s
		}
		if makeSession(false).accept(r) || !makeSession(true).accept(r) {
			t.Fatal(test, "grant")
		}
		if test != "mark" {
			s := makeSession(true)
			s.task = nil
			r.TaskID = ""
			r.Step = 0
			if s.accept(r) {
				t.Fatal(test, "ordinary control")
			}
		}
		if test == "drag" || test == "mark" {
			r.End = &skyEnd{X: &x}
			if makeSession(true).accept(r) {
				t.Fatal(test, "missing axis")
			}
		}
	}
	literal := skyLocalTask{goal: `Find "Café Été"`}
	if !literal.searchLiteral("Café Été") || literal.searchLiteral("Café") || literal.searchLiteral("Café Été\n") {
		t.Fatal("wrong search literal")
	}
}

// No real input driver or display.
func TestSkyTaskGrant(t *testing.T) {
	const id = "00000000-0000-4000-8000-000000000033"
	for _, tc := range []string{"normal", "denied", "approved", "replay", "expired", "stopped", "decline", "focus", "foreign", "no_check", "limit", "cancel"} {
		t.Run(tc, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			fake := &skyFake{focus: skyFocus{3, 5, "test", 9}}
			s := skyConnection{ctx: ctx, task: &skyLocalTask{}, input: &skyGuard{platform: fake, d: skyDisplay{X: -1600, Y: 120, Width: 1600, Height: 900}}}
			offer := skyRequest{ID: 2, Type: "start_task", TaskID: id, Goal: "Open the subtitles menu"}
			if tc == "normal" {
				s.task = nil
				if s.accept(offer) {
					t.Fatal("ordinary share accepted task")
				}
				return
			}
			if s.accept(skyRequest{ID: 1, Type: "capture", Prepare: true, Step: 1, TaskID: id}) || !s.accept(offer) {
				t.Fatal("grant sequence")
			}
			approval := skyReply{ID: 2, TaskID: id, Approve: tc != "denied"}
			if tc == "foreign" {
				approval.TaskID = "bad"
			}
			s.resolve(&approval)
			if fake.posted != 0 {
				t.Fatal("input on approval")
			}
			if !approval.OK {
				if tc != "denied" && tc != "foreign" {
					t.Fatal("unexpected refusal")
				}
				if s.accept(skyRequest{ID: 3, Type: "capture", Step: 1, TaskID: id}) {
					t.Fatal("read without approval")
				}
				return
			}
			if tc == "replay" {
				offer.ID = 3
				if s.accept(offer) {
					t.Fatal("approved twice")
				}
				return
			}
			for step := 1; step <= 6; step++ {
				seq := uint32(10 * step)
				arm := skyRequest{ID: seq, Type: "capture", TaskID: id, Step: step, Prepare: true}
				if tc == "focus" && step == 2 {
					fake.focus.front = "other"
				}
				ok := s.accept(arm)
				if step == 6 || step == 2 && (tc == "focus" || tc == "no_check") {
					if ok || fake.posted != step-1 {
						t.Fatal("unsafe rearm", step)
					}
					return
				}
				if !ok {
					t.Fatalf("arm %d", step)
				}
				action := skyRequest{ID: seq + 1, Frame: seq, Type: "click", TaskID: id, Step: step, X: .25, Y: .5, Verified: true}
				if !s.accept(action) {
					t.Fatal("preview")
				}
				switch tc {
				case "expired":
					s.task.until = time.Now().Add(-time.Second)
				case "cancel":
					if !s.accept(skyRequest{ID: action.ID, Type: "cancel", TaskID: id, Step: step}) {
						t.Fatal("cancel")
					}
				case "stopped":
					cancel()
				}
				p := skyReply{ID: action.ID, TaskID: id, Approve: tc != "decline"}
				s.resolve(&p)
				if tc == "expired" || tc == "stopped" || tc == "cancel" || tc == "decline" {
					if p.OK || fake.posted != 0 {
						t.Fatal("unauthorized action")
					}
					return
				}
				if !p.OK || fake.posted != step || s.accept(action) {
					t.Fatal("wrong outcome")
				}
				if tc == "approved" {
					return
				}
				if tc != "no_check" {
					if !s.accept(skyRequest{ID: seq + 2, Type: "capture", Step: step, TaskID: id}) {
						t.Fatal("post-action check")
					}
					s.resolve(&skyReply{ID: seq + 2, JPEG: []byte("synthetic")})
				}
			}
		})
	}
}
