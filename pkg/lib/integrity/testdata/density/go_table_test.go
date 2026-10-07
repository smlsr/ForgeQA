package fixture

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTable(t *testing.T) {
	cases := []struct{ in, want int }{
		{1, 2},
		{2, 4},
	}
	for _, c := range cases {
		got := double(c.in)
		assert.Equal(t, c.want, got)
		require.NoError(t, nil)
	}
}
