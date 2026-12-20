package rocky

import (
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"github.com/ajay-v11/erid/server/agent"
	"github.com/ajay-v11/erid/server/api"
)

// Only the subscription belongs to this HTTP request. The turn lives until
// it completes, is stopped explicitly, or the server shuts down.
//
// A stream that ends without a done event was cut (a slow reader the bus
// dropped, shutdown, a proxy). The client resumes with after=<last seq>
// and the epoch; the bus keeps the whole latest turn, so nothing is lost.
func (s *Service) stream(w http.ResponseWriter, r *http.Request, id, after, turn int64) {
	replay, live, cancel := s.engine.Subscribe(id, after)
	defer cancel()
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store, no-transform")
	rc := http.NewResponseController(w)
	write := func(frame string) bool {
		// Renew the write deadline per frame so stalled clients still time out.
		_ = rc.SetWriteDeadline(time.Now().Add(30 * time.Second))
		_, err := fmt.Fprint(w, frame)
		return err == nil && rc.Flush() == nil
	}
	if !write(": connected\n\n") {
		return
	}
	send := func(e agent.Event) bool {
		if turn != 0 && turn != e.Turn {
			return false
		}
		if e.Type == agent.EvReasoning || e.Message != nil && e.Message.Hidden {
			return true
		}
		out := api.RockyEvent{Seq: e.Seq, Epoch: s.epoch, ChatId: id, Turn: e.Turn, Type: e.Type}
		if e.Text != "" {
			out.Text = &e.Text
		}
		if e.Model != "" {
			out.Model = &e.Model
			out.Fallback = &e.Fallback
		}
		if e.Stopped {
			out.Stopped = &e.Stopped
		}
		if e.Error != "" {
			msg := "Reply interrupted"
			out.Error = &msg
		}
		if e.Message != nil {
			m := publicMessage(*e.Message)
			out.Message = &m
		}
		if e.Tool != "" {
			out.Tool = &e.Tool
		}
		if e.Receipt != nil {
			rc := publicReceipt(*e.Receipt)
			out.Receipt = &rc
		}
		if e.Proposal != nil {
			p := publicProposal(*e.Proposal)
			out.Proposal = &p
		}
		data, err := json.Marshal(out)
		return err == nil && write(fmt.Sprintf("id: %d\ndata: %s\n\n", e.Seq, data)) && e.Type != agent.EvDone
	}
	for _, e := range replay {
		if !send(e) {
			return
		}
	}
	if !s.engine.Running(id) && len(live) == 0 {
		return
	}
	tick := time.NewTicker(12 * time.Second)
	defer tick.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.closing:
			// Turns have ended and published done; send what is queued.
			for {
				select {
				case e, ok := <-live:
					if !ok || !send(e) {
						return
					}
				default:
					return
				}
			}
		case e, ok := <-live:
			if !ok || !send(e) {
				return
			}
		case <-tick.C:
			if !s.engine.Running(id) && len(live) == 0 || !write(": keepalive\n\n") {
				return
			}
		}
	}
}
