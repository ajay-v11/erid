package rocky

import (
	"math"
	"testing"

	"github.com/ajay-v11/erid/server/agent"
)

func TestReplyCostIncludesHiddenToolRounds(t *testing.T) {
	rows := []agent.Message{
		{Role: "user"},
		{Role: "assistant", Hidden: true, Cost: 0.02, Currency: "INR"},
		{Role: "tool", Hidden: true},
		{Role: "assistant", Hidden: true, Cost: 0.001, Currency: "USD"},
		{Role: "assistant", Cost: 0.01, Currency: "INR"},
		{Role: "user"},
		{Role: "assistant", Cost: 0.01, Currency: "INR"},
		{Role: "user"},
		{Role: "assistant", Hidden: true, Cost: 0.05, Currency: "INR"},
		{Role: "assistant", Error: "failed"},
	}
	got := withTurnCosts(rows)
	for i, want := range map[int]float64{4: 0.03, 6: 0.01, 9: 0.05} {
		if math.Abs(got[i].Cost-want) > 1e-9 || got[i].Currency != "INR" {
			t.Errorf("message %d: %v %s, want %v INR", i, got[i].Cost, got[i].Currency, want)
		}
	}
	if rows[4].Cost != 0.01 {
		t.Error("the stored rows were changed")
	}
}
