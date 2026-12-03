package internal

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/reel"
)

func TestDeclareReelRenderOptions(t *testing.T) {
	t.Parallel()

	var renderer *reel.Renderer

	err := fx.ValidateApp(append(DeclareReelRenderOptions(), fx.Populate(&renderer))...)

	require.NoError(t, err)
}
