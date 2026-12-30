package click

import (
	"strconv"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestNewClickHeaderBounds(t *testing.T) {
	for _, size := range []int{0, 511, 512, 513, 2047, 2048, 2049, 100000} {
		t.Run(strconv.Itoa(size), func(t *testing.T) {
			ref := strings.Repeat("a", size)
			agent := strings.Repeat("b", size)
			c, err := NewClick(1, ref, "", agent)
			if err != nil {
				t.Fatal(err)
			}
			if len(c.Referrer) != min(size, 2048) || len(c.UserAgent) != min(size, 512) {
				t.Fatalf("lengths referrer=%d agent=%d", len(c.Referrer), len(c.UserAgent))
			}
		})
	}
}

func TestNewClickHeaderBoundsUTF8(t *testing.T) {
	ref := strings.Repeat("é", 1023) + "界"
	agent := strings.Repeat("é", 255) + "界"
	c, err := NewClick(1, ref, "", agent)
	if err != nil {
		t.Fatal(err)
	}
	if !utf8.ValidString(c.Referrer) || !utf8.ValidString(c.UserAgent) ||
		len(c.Referrer) > 2048 || len(c.UserAgent) > 512 {
		t.Fatalf("invalid bounded headers: %q %q", c.Referrer, c.UserAgent)
	}
}
