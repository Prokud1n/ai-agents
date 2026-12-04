package teamchat

import (
	"context"
	"errors"

	"go.uber.org/fx"

	"github.com/Prokud1n/ai-agents/internal/gateway"
	"github.com/Prokud1n/ai-agents/internal/tasks"
)

// errEditingPaused: the editor has no agent since the product editor was removed (W3.1).
var errEditingPaused = errors.New("the editing in the chat is paused")

// EditorRoute fails every task of the editor at once with editingPausedText (a part of Module): a task queued before
// the product editor was removed, or a revision of its video draft, would otherwise go to the agents' model, which has
// no editor. internal.TestTaskRoutes checks the group.
var EditorRoute = fx.Provide(fx.Annotate(newEditorRoute, fx.ResultTags(tasks.RoutesGroup)))

func newEditorRoute() tasks.Route {
	return tasks.Route{Agent: string(gateway.EditorRole), Executor: pausedEditor{}}
}

// pausedEditor is the executor of the editor's tasks while the editing in the chat is paused.
type pausedEditor struct{}

func (pausedEditor) Execute(context.Context, *tasks.ExecuteData) (tasks.Output, error) {
	return tasks.Output{}, &tasks.PermanentError{Message: editingPausedText, Err: errEditingPaused}
}
