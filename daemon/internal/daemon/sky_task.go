package daemon

import (
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Local limits are independent of the remote planner. Only an offer reaches
// the shell before approval, and nothing on the socket can approve one.
type skyLocalTask struct {
	id, front, goal string
	until           time.Time
	sent, observed  int
	after, last     uint32
}

func (g *skyGuard) skyForeground() string { return g.start.front }

func (t *skyLocalTask) sameForeground(input skyInput) bool {
	driver, ok := input.(interface{ skyForeground() string })
	if !ok {
		return false
	}
	front := driver.skyForeground()
	if t.front == "" {
		t.front = front
	}
	if front == "" || front != t.front {
		t.until = time.Time{}
		return false
	}
	return true
}

// Validate against the exact locally confirmed goal again. No unquoted
// content, simulated keys, multi-line text or substitution from the screen.
func (t *skyLocalTask) searchLiteral(text string) bool {
	if text == "" || strings.TrimSpace(text) != text || utf8.RuneCountInString(text) > 80 || strings.Count(t.goal, "\"") != 2 || !strings.Contains(t.goal, "\""+text+"\"") {
		return false
	}
	for _, r := range text {
		if !(unicode.IsLetter(r) || unicode.IsNumber(r) || r == ' ' || r == '-') {
			return false
		}
	}
	return true
}

func (t *skyLocalTask) accept(s *skyConnection, r skyRequest) bool {
	if r.Type == "cancel" {
		return s.pending != nil && r.ID == s.pending.ID && r.TaskID == t.id
	}
	if r.ID <= t.last || s.pending != nil || s.input == nil {
		return false
	}
	t.last = r.ID
	if r.Type == "start_task" {
		if t.id != "" || !skyUUID.MatchString(r.TaskID) || r.Step != 0 || r.Prepare || r.Verified || len(r.Goal) > 600 ||
			strings.TrimSpace(r.Goal) == "" || strings.IndexFunc(r.Goal, func(c rune) bool { return !unicode.IsPrint(c) || c == unicode.ReplacementChar }) >= 0 {
			return false
		}
		t.id, t.goal = r.TaskID, r.Goal
		return true
	}
	if r.Goal != "" || t.id == "" || r.TaskID != t.id || time.Now().After(t.until) || r.Warm {
		return false
	}
	if r.Type == "capture" && !r.Prepare && !r.Verified {
		if t.sent > 0 && r.Step == t.sent {
			t.after = r.ID
			return true
		}
		return r.Step == t.sent+1
	}
	if r.Step != t.sent+1 || t.sent >= 5 || t.observed != t.sent {
		return false
	}
	switch r.Type {
	case "capture":
		return r.Prepare && !r.Verified && s.frame == 0
	case "crop":
		return s.frame != 0 && r.Frame == s.frame && !r.Prepare && !r.Verified
	case "type_search":
		return !r.Prepare && r.Verified && t.searchLiteral(r.Text)
	case "click", "scroll_down", "scroll_up", "drag", "right_click", "find":
		return !r.Prepare && r.Verified
	}
	return false
}
