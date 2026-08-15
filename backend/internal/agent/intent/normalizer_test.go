package intent

import (
	"testing"
)

func TestNormalizer_TrimSpace(t *testing.T) {
	n := NewNormalizer()
	result := n.Normalize("  hello world  ")
	if result.Cleaned != "hello world" {
		t.Errorf("expected 'hello world', got %q", result.Cleaned)
	}
}

func TestNormalizer_FullWidthToHalfWidth(t *testing.T) {
	n := NewNormalizer()
	result := n.Normalize("ＡＢＣ１２３")
	if result.Cleaned != "ABC123" {
		t.Errorf("expected 'ABC123', got %q", result.Cleaned)
	}
	result = n.Normalize("ｈｅｌｌｏ\u3000ｗｏｒｌｄ")
	if result.Cleaned != "hello world" {
		t.Errorf("expected 'hello world', got %q", result.Cleaned)
	}
}

func TestNormalizer_ControlChars(t *testing.T) {
	n := NewNormalizer()
	result := n.Normalize("hello\x00\x01\x02world")
	if result.Cleaned != "helloworld" {
		t.Errorf("expected 'helloworld', got %q", result.Cleaned)
	}
}

func TestNormalizer_CollapseSpaces(t *testing.T) {
	n := NewNormalizer()
	result := n.Normalize("hello    world     end")
	if result.Cleaned != "hello world end" {
		t.Errorf("expected 'hello world end', got %q", result.Cleaned)
	}
}

func TestNormalizer_LengthTruncation(t *testing.T) {
	n := NewNormalizer()
	n.maxLength = 5
	result := n.Normalize("abcdefghij")
	if !result.Truncated {
		t.Error("expected truncated=true")
	}
	if result.Length != 5 {
		t.Errorf("expected length=5, got %d", result.Length)
	}
}

func TestNormalizer_EmptyInput(t *testing.T) {
	n := NewNormalizer()
	result := n.Normalize("   ")
	if result.Cleaned != "" {
		t.Errorf("expected empty string, got %q", result.Cleaned)
	}
}
