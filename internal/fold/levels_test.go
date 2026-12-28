package fold

import (
	"reflect"
	"testing"

	"overgeared-codex/internal/codex"
)

func TestExact(t *testing.T) {
	for _, tt := range []struct {
		statement Statement
		want      int
		ok        bool
	}{
		{Statement{Value: "187"}, 187, true},
		{Statement{Value: " 1,250 "}, 1250, true},
		{Statement{Value: "over 70"}, 0, false},
		{Statement{Value: "150+"}, 0, false},
		{Statement{Value: "Master"}, 0, false},
		{Statement{Value: "five"}, 0, false},
		{Statement{Value: "12,50"}, 0, false},
		{Statement{Value: "99999999999999999999"}, 0, false},
		{Statement{Value: "-2", Change: true}, 0, false},
		{Statement{Value: "2", Change: true}, 0, false},
		{Statement{Value: "80", Source: "speech"}, 0, false},
	} {
		if got, ok := tt.statement.Exact(); got != tt.want || ok != tt.ok {
			t.Errorf("%+v: got %d, %t; want %d, %t", tt.statement, got, ok, tt.want, tt.ok)
		}
	}
}

func TestLevels(t *testing.T) {
	s := Of(0, []codex.Event{
		event(1, 1, "stat", 1, 0, is("Level", "4")),
		event(2, 2, "stat", 1, 0, is("level", "7")),
		event(3, 2, "stat", 1, 0, is("level", "8")),
		event(4, 3, "stat", 1, 0, is("level", "over 20")),
		event(5, 4, "stat", 1, 0, is("level", "90"), said),
		event(6, 5, "stat", 1, 5, is("level", "50")),
		event(7, 6, "stat", 1, 0, change("level", "+1")),
	}, entities)
	want := []Point{{Chapter: 1, Level: 4, Event: 1}, {Chapter: 2, Level: 8, Event: 3}}
	if got := s.Levels(); !reflect.DeepEqual(got, want) {
		t.Errorf("got %+v, want %+v", got, want)
	}
	if level := s.Level(); level == nil || level.About.Name != "" || level.Value.Value != "8" {
		t.Errorf("level: got %+v, want 8", level)
	}
	if got := (State{}).Levels(); got != nil {
		t.Errorf("without a level: got %+v", got)
	}
}
