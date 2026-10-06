package fixture

import "testing"

// assert.Equal(t, 1, 1) in a doc comment does not count
func TestComments(t *testing.T) {
	// require.NoError(t, err)
	msg := "assert.Equal(t, 1, 2)"
	/* t.Fatal("block") */
	raw := `t.Error("raw")`
	if msg == raw {
		t.Error("same")
	}
}
