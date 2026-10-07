package fixture

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestHelpers(t *testing.T) {
	a := assert.New(t)
	assertDelivered(t)
	requireStarted(t, 3)
	a.Equal(1, 1)
}

func assertDelivered(t *testing.T) {}
