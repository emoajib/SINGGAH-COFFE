package handler

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestBUG054_ExecSingleFlight verifies only one external backup/sync/restore command
// can hold execLock at a time so concurrent requests get HTTP 409 instead of fork storms.
// Vetted by AI - Manual Review Required by Senior Engineer/Manager
func TestBUG054_ExecSingleFlight(t *testing.T) {
	require.True(t, acquireExecLock(), "first acquisition should succeed")
	defer releaseExecLock()

	assert.False(t, acquireExecLock(), "concurrent acquisition must be rejected")
	releaseExecLock()

	require.True(t, acquireExecLock(), "lock must be acquirable again after release")
}
