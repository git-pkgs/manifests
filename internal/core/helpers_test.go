package core

import (
	"reflect"
	"testing"
)

func TestForEachLineDropsTheCarriageReturnOfCRLF(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    []string
	}{
		{"LF", "a\nb\n", []string{"a", "b"}},
		{"CRLF", "a\r\nb\r\n", []string{"a", "b"}},
		{"CRLF without a final newline", "a\r\nb", []string{"a", "b"}},
		{"last line ending in a carriage return", "a\r\nb\r", []string{"a", "b"}},
		{"spaces before the carriage return stay", "a \r\n", []string{"a "}},
		{"mixed endings", "a\r\nb\nc\r\n", []string{"a", "b", "c"}},
		{"empty CRLF line", "a\r\n\r\nb\r\n", []string{"a", "", "b"}},
		{"carriage return inside a line", "a\rb\r\n", []string{"a\rb"}},
		{"only one carriage return is taken off", "a\r\r\n", []string{"a\r"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			ForEachLine(tt.content, func(line string) bool {
				got = append(got, line)
				return true
			})
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ForEachLine(%q) = %q, want %q", tt.content, got, tt.want)
			}
		})
	}
}

func TestForEachLineStopsWhenTheCallbackReturnsFalse(t *testing.T) {
	var got []string
	ForEachLine("a\r\nb\r\nc\r\n", func(line string) bool {
		got = append(got, line)
		return line != "b"
	})
	if want := []string{"a", "b"}; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q, want %q", got, want)
	}
}
