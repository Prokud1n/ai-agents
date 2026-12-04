package internal

import (
	"log/slog"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"go.uber.org/fx"
	"go.uber.org/fx/fxtest"

	"github.com/Prokud1n/ai-agents/internal/agents"
	"github.com/Prokud1n/ai-agents/internal/gateway"
	"github.com/Prokud1n/ai-agents/internal/ideas"
	"github.com/Prokud1n/ai-agents/internal/providers/postgres"
	"github.com/Prokud1n/ai-agents/internal/tasks"
	"github.com/Prokud1n/ai-agents/internal/teamchat"
)

func TestDeclareOptions(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		options []fx.Option
	}{
		{name: "application", options: DeclareApplicationOptions()},
		{name: "agent run", options: DeclareAgentRunOptions()},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := fx.ValidateApp(tt.options...)

			require.NoError(t, err)
		})
	}
}

// TestApplicationWiresGatewayToTasks checks only that the application graph resolves gateway.Handler,
// tasks.Notifier and teamchat.Handler: ValidateApp runs no constructors. That the gateway really gets
// teamchat.Handler and drafts go to Telegram is checked by teamchat's TestIntegrationGatewayTaskCycle; the
// notifier choice by the config — by TestNewNotifierFollowsGateway.
func TestApplicationWiresGatewayToTasks(t *testing.T) {
	t.Parallel()

	err := fx.ValidateApp(append(DeclareApplicationOptions(),
		fx.Invoke(func(gateway.Handler, tasks.Notifier, *teamchat.Handler) {}),
		fx.Invoke(func(tasks.Executor) {}),
		fx.Invoke(func(*ideas.Service) {}),
		fx.Invoke(fx.Annotate(func([]tasks.Route) {}, fx.ParamTags(tasks.RoutesGroup))),
	)...)

	require.NoError(t, err)
}

// TestTaskRoutes builds the routes put into tasks.RoutesGroup: without the group tag (or the route left out of its
// module) the tasks would silently go to the agents' model. The real ideas.Module is built with empty dependencies
// (its constructors do no I/O). The product editor was removed (W3.1): the editor's tasks go to teamchat.EditorRoute,
// which fails them at once with an honest answer.
func TestTaskRoutes(t *testing.T) {
	t.Parallel()

	var routes []tasks.Route

	app := fxtest.New(t,
		ideas.Module,
		teamchat.EditorRoute,
		fx.Supply(&postgres.Client{}, &agents.Runtime{}, slog.New(slog.DiscardHandler)),
		fx.Invoke(fx.Annotate(func(group []tasks.Route) { routes = group }, fx.ParamTags(tasks.RoutesGroup))),
	)
	app.RequireStart()
	app.RequireStop()

	byKey := make(map[string]tasks.Executor, len(routes))
	for _, r := range routes {
		byKey[r.Agent+"/"+r.Kind] = r.Executor
	}

	require.Len(t, byKey, 2)
	assert.IsType(t, &ideas.Executor{}, byKey[ideas.AgentName+"/"+ideas.TaskKind])

	editor, ok := byKey[string(gateway.EditorRole)+"/"]
	require.True(t, ok, "every task of the editor is routed")

	_, err := editor.Execute(t.Context(), &tasks.ExecuteData{})

	var permanent *tasks.PermanentError
	require.ErrorAs(t, err, &permanent, "the editor's task fails at once, without retries or the agents' model")
	assert.NotEmpty(t, permanent.Message)

	_, err = tasks.NewRoutingExecutor(nil, routes)
	require.NoError(t, err, "the routes do not overlap")
}
