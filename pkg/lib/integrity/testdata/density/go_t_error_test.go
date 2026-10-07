package fixture

import "testing"

func TestErrors(t *testing.T) {
	got := run()
	if got != 1 {
		t.Errorf("got %d", got)
	}
	if got > 5 {
		t.Fatal("too big")
	}
	t.Log("done")
}

func Test_second(t *testing.T) {
	t.Run("sub", func(t *testing.T) {
		t.Fail()
	})
}
