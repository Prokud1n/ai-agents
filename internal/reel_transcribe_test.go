package internal

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/reel"
)

func TestDeclareReelTranscribeOptions(t *testing.T) {
	t.Parallel()

	var preparer *reel.Preparer

	err := fx.ValidateApp(append(DeclareReelTranscribeOptions(), fx.Populate(&preparer))...)

	require.NoError(t, err)
}
