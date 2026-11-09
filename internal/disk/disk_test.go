package disk

import (
	"errors"
	"testing"
)

func TestOf(t *testing.T) {
	s, err := Of(t.TempDir())
	if errors.Is(err, ErrUnsupported) {
		t.Skip(err)
	}
	if err != nil {
		t.Fatal(err)
	}
	if s.Total == 0 || s.Free > s.Total {
		t.Errorf("space = %+v", s)
	}
}
