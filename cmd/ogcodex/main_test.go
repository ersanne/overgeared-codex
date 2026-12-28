package main

import (
	"reflect"
	"testing"
)

func TestParseRange(t *testing.T) {
	tests := []struct {
		in       string
		from, to int
		ok       bool
	}{
		{"1-10", 1, 10, true},
		{"7", 7, 7, true},
		{"", 0, 0, false},
		{"10-1", 0, 0, false},
		{"a-3", 0, 0, false},
		{"1-", 0, 0, false},
	}
	for _, tt := range tests {
		from, to, err := parseRange(tt.in)
		if (err == nil) != tt.ok || from != tt.from || to != tt.to {
			t.Errorf("parseRange(%q) = %d, %d, %v; want %d, %d, ok=%v", tt.in, from, to, err, tt.from, tt.to, tt.ok)
		}
	}
}

func TestRanges(t *testing.T) {
	tests := []struct {
		in   []int
		want string
	}{
		{nil, "none"},
		{[]int{5}, "5"},
		{[]int{3, 1, 2, 7, 9, 10, 2}, "1-3, 7, 9-10"},
	}
	for _, tt := range tests {
		if got := ranges(tt.in); got != tt.want {
			t.Errorf("ranges(%v) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestGaps(t *testing.T) {
	if got, want := gaps([]int{1, 2, 5, 7}), []int{3, 4, 6}; !reflect.DeepEqual(got, want) {
		t.Errorf("gaps = %v, want %v", got, want)
	}
	if got := gaps([]int{4, 5}); got != nil {
		t.Errorf("gaps = %v, want none", got)
	}
}

func TestParseChapters(t *testing.T) {
	tests := []struct {
		in   string
		want []int
	}{
		{"7", []int{7}},
		{"1-3", []int{1, 2, 3}},
		{"52, 2,3,50-52", []int{2, 3, 50, 51, 52}},
		{"", nil},
		{"2,,3", nil},
		{"2,x", nil},
	}
	for _, tt := range tests {
		got, err := parseChapters(tt.in)
		if (err == nil) != (tt.want != nil) || !reflect.DeepEqual(got, tt.want) {
			t.Errorf("parseChapters(%q) = %v, %v; want %v", tt.in, got, err, tt.want)
		}
	}
}
