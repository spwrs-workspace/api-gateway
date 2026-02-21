package ratelimit

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDetectTier(t *testing.T) {
	assert.Equal(t, "premium", detectTier("premium-user123"))
	assert.Equal(t, "free", detectTier("user123"))
	assert.Equal(t, "free", detectTier(""))
}
