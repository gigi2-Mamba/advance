package intent

import (
	"testing"
)

func TestACAutomaton_BasicMatch(t *testing.T) {
	ac := NewACAutomaton()
	ac.Insert("he")
	ac.Insert("she")
	ac.Insert("his")
	ac.Insert("hers")
	ac.Build()

	matches := ac.Search("ushers")
	if len(matches) != 3 {
		t.Fatalf("expected 3 matches, got %d: %+v", len(matches), matches)
	}

	patterns := make(map[string]bool)
	for _, m := range matches {
		patterns[m.Pattern] = true
	}
	for _, expected := range []string{"she", "he", "hers"} {
		if !patterns[expected] {
			t.Errorf("expected pattern %q not found", expected)
		}
	}
}

func TestACAutomaton_Contains(t *testing.T) {
	ac := NewACAutomaton()
	ac.Insert("敏感")
	ac.Insert("attack")
	ac.Build()

	tests := []struct {
		name string
		text string
		want bool
	}{
		{"命中中文敏感词", "这是一段敏感内容", true},
		{"命中英文攻击词", "this is an attack vector", true},
		{"未命中", "正常文本内容", false},
		{"空文本", "", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ac.Contains(tt.text); got != tt.want {
				t.Errorf("Contains(%q) = %v, want %v", tt.text, got, tt.want)
			}
		})
	}
}

func TestACAutomaton_OverlappingPatterns(t *testing.T) {
	ac := NewACAutomaton()
	ac.Insert("ab")
	ac.Insert("bc")
	ac.Insert("abc")
	ac.Build()

	matches := ac.Search("abc")
	if len(matches) != 3 {
		t.Fatalf("expected 3 overlapping matches, got %d", len(matches))
	}
}

func TestACAutomaton_NoMatch(t *testing.T) {
	ac := NewACAutomaton()
	ac.Insert("hello")
	ac.Insert("world")
	ac.Build()

	if matches := ac.Search("goodbye"); len(matches) != 0 {
		t.Fatalf("expected 0 matches, got %d", len(matches))
	}
	if ac.Contains("goodbye") {
		t.Error("Contains should return false")
	}
}

func TestACAutomaton_EmptyPattern(t *testing.T) {
	ac := NewACAutomaton()
	ac.Insert("")
	ac.Insert("ok")
	ac.Build()

	if matches := ac.Search("ok"); len(matches) != 1 {
		t.Fatalf("expected 1 match, got %d", len(matches))
	}
}
