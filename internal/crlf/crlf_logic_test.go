package crlf

import (
	"slices"
	"testing"
)

func TestUniform(t *testing.T) {
	for _, tt := range []struct {
		content []byte
		want    bool
	}{
		{nil, false},
		{[]byte(""), false},
		{[]byte("a"), false},
		{[]byte("a\n"), false},
		{[]byte("\n\n"), false},
		{[]byte("\r\n"), true},
		{[]byte("a\r\n"), true},
		{[]byte("a\r\nb\r\n"), true},
		// The last line need not have a line break.
		{[]byte("a\r\nb"), true},
		{[]byte("a\r\nb\n"), false},
		{[]byte("a\nb\r\n"), false},
		{[]byte("\n\r"), false},
		// A CR alone is no line break, and changes nothing about those there are.
		{[]byte("a\r"), false},
		{[]byte("a\rb\r\n"), true},
		{[]byte("a\r\r\n"), true},
	} {
		if got := Uniform(tt.content); got != tt.want {
			t.Errorf("Uniform(%q) = %v, want %v", tt.content, got, tt.want)
		}
	}
}

func TestToCRLF(t *testing.T) {
	for _, tt := range []struct{ b, want []byte }{
		{nil, nil},
		{[]byte("a"), []byte("a")},
		{[]byte("\n"), []byte("\r\n")},
		{[]byte("a\nb"), []byte("a\r\nb")},
		{[]byte("a\n\nb\n"), []byte("a\r\n\r\nb\r\n")},
		{[]byte("日本\n"), []byte("日本\r\n")},
	} {
		if got := ToCRLF(tt.b); !slices.Equal(got, tt.want) {
			t.Errorf("ToCRLF(%q) = %q, want %q", tt.b, got, tt.want)
		}
	}
}

func TestToLF(t *testing.T) {
	for _, tt := range []struct{ b, want []byte }{
		{nil, nil},
		{[]byte("a"), []byte("a")},
		{[]byte("a\nb\n"), []byte("a\nb\n")},
		{[]byte("\r\n"), []byte("\n")},
		{[]byte("a\r\n\r\nb\r\n"), []byte("a\n\nb\n")},
		{[]byte("a\r\nb\nc"), []byte("a\nb\nc")},
		// A CR that is not right before an LF stays.
		{[]byte("a\rb"), []byte("a\rb")},
		{[]byte("a\r"), []byte("a\r")},
		{[]byte("a\r\r\n"), []byte("a\r\n")},
		{[]byte("\n\r"), []byte("\n\r")},
	} {
		if got := ToLF(tt.b); !slices.Equal(got, tt.want) {
			t.Errorf("ToLF(%q) = %q, want %q", tt.b, got, tt.want)
		}
	}
}
