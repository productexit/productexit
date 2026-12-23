package safego

import (
	"errors"
	"slices"
	"testing"
)

func TestEachGoesOnAfterAFailure(t *testing.T) {
	bad := errors.New("bad row")
	var done []int
	err := Each(t.Context(), "rows", []int{1, 2, 3, 4}, func(n int) error {
		switch n {
		case 1:
			return bad
		case 3:
			panic("broken row")
		}
		done = append(done, n)
		return nil
	})
	if !errors.Is(err, bad) {
		t.Errorf("err = %v; want the failure reported", err)
	}
	if !slices.Equal(done, []int{2, 4}) {
		t.Errorf("done = %v; want 2 and 4", done)
	}
}
