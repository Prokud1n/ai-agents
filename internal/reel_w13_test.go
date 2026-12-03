package internal

import (
	"testing"

	"github.com/stretchr/testify/require"
	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/reel"
)

func TestDeclareReelMeasureOptions(t *testing.T) {
	t.Parallel()

	var measurer *reel.Measurer

	require.NoError(t, fx.ValidateApp(append(DeclareReelMeasureOptions(), fx.Populate(&measurer))...))
}

func TestDeclareReelRetranscribeOptions(t *testing.T) {
	t.Parallel()

	var retranscriber *reel.Retranscriber

	require.NoError(t, fx.ValidateApp(append(DeclareReelRetranscribeOptions(), fx.Populate(&retranscriber))...))
}

func TestDeclareReelFramesOptions(t *testing.T) {
	t.Parallel()

	var framer *reel.Framer

	require.NoError(t, fx.ValidateApp(append(DeclareReelFramesOptions(), fx.Populate(&framer))...))
}
