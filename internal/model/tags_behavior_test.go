package model_test

import (
	"testing"

	"shield/internal/model"
)

// A drive carries its labels as one comma separated field, because that is how
// the site writes them into the log. An empty field means the drive has no labels
// at all, so it has to come back as an empty list: splitting an empty string on a
// separator hands back a single empty piece, and that piece would show up
// everywhere as one nameless label.

func TestTagListOfAnEmptyField(t *testing.T) {
	for _, field := range []string{"", " ", "   ", "\t", "\n", " \t\n "} {
		got := model.SplitTags(field)
		if got == nil {
			t.Errorf("SplitTags(%q) handed back nil, want an empty list", field)
			continue
		}
		if len(got) != 0 {
			t.Errorf("SplitTags(%q) handed back %d label(s) %q, want none", field, len(got), got)
		}
	}
}

func TestTagListOfOneLabel(t *testing.T) {
	cases := []struct {
		field string
		want  string
	}{
		{"过江", "过江"},
		{" 过江 ", "过江"},
		{"过江,", "过江"},
		{",过江", "过江"},
		{" , 过江 , ", "过江"},
	}
	for _, tc := range cases {
		got := model.SplitTags(tc.field)
		if len(got) != 1 {
			t.Errorf("SplitTags(%q) handed back %d label(s) %q, want one", tc.field, len(got), got)
			continue
		}
		if got[0] != tc.want {
			t.Errorf("SplitTags(%q)[0] = %q, want %q", tc.field, got[0], tc.want)
		}
	}
}

func TestTagListKeepsTheOrderOfTheField(t *testing.T) {
	got := model.SplitTags("过江,夜间限速,重点监测")
	want := []string{"过江", "夜间限速", "重点监测"}
	if len(got) != len(want) {
		t.Fatalf("SplitTags handed back %d label(s) %q, want %d", len(got), got, len(want))
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("label %d = %q, want %q", i, got[i], want[i])
		}
	}
}

func TestTagListDropsTheEmptyPieces(t *testing.T) {
	cases := []struct {
		field string
		want  int
	}{
		{"过江,,重点监测", 2},
		{"过江, ,重点监测", 2},
		{",,", 0},
		{" , , ", 0},
		{"a,b,c,", 3},
		{",a,b,c", 3},
	}
	for _, tc := range cases {
		if got := model.SplitTags(tc.field); len(got) != tc.want {
			t.Errorf("SplitTags(%q) handed back %d label(s) %q, want %d",
				tc.field, len(got), got, tc.want)
		}
	}
}

func TestTagListNeverHandsBackABlankLabel(t *testing.T) {
	// Whatever the field looks like, no label may be the empty string: a nameless
	// label would be printed and counted like any other.
	fields := []string{
		"", " ", ",", ",,", "过江", "过江,", ",过江", "过江,,重点监测",
		"a, ,b", " a , b ", "\t,\n", "过江,夜间限速,重点监测",
	}
	for _, field := range fields {
		for i, label := range model.SplitTags(field) {
			if label == "" {
				t.Errorf("SplitTags(%q) label %d is blank", field, i)
			}
		}
	}
}

func TestTagListCountsWhatTheFieldReallyHolds(t *testing.T) {
	cases := []struct {
		field string
		want  int
	}{
		{"", 0},
		{"已贯通", 1},
		{"过江,夜间限速", 2},
		{"过江,夜间限速,重点监测", 3},
		{"a,b,c,d", 4},
	}
	for _, tc := range cases {
		if got := len(model.SplitTags(tc.field)); got != tc.want {
			t.Errorf("SplitTags(%q) counted %d label(s), want %d", tc.field, got, tc.want)
		}
	}
}

func TestTagListIsSafeToAppendTo(t *testing.T) {
	// The caller gets a list of its own, so it may append to it without touching
	// anything the model holds.
	first := model.SplitTags("")
	first = append(first, "临时")
	if len(first) != 1 || first[0] != "临时" {
		t.Fatalf("appending to the labels of an empty field gave %q", first)
	}
	if got := model.SplitTags(""); len(got) != 0 {
		t.Errorf("the labels of an empty field are now %q", got)
	}
}
