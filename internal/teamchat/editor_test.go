package teamchat

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/Prokud1n/ai-agents/internal/gateway"
	"github.com/Prokud1n/ai-agents/internal/tasks"
)

// TestEditorRoute: every task of the editor (a queued one of before W3.1 or a revision of its video draft) fails at
// once with the honest answer, not with «no such agent».
func TestEditorRoute(t *testing.T) {
	t.Parallel()

	route := newEditorRoute()
	assert.Equal(t, string(gateway.EditorRole), route.Agent)
	assert.Empty(t, route.Kind, "every kind of the editor's tasks")

	_, err := route.Executor.Execute(t.Context(), &tasks.ExecuteData{})

	var permanent *tasks.PermanentError
	require.ErrorAs(t, err, &permanent)
	assert.Equal(t, editingPausedText, permanent.Message)
}
