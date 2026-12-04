// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package workflows

import (
	"context"
	"errors"

	hostplugin "github.com/therealmcsparrow/mcharbor/core/plugin"
)

// pluginNodeRuntime forwards `plugin:<slug>:<key>` canvas actions to the plugin
// runtime's node executors. The runtime is resolved per call: it lands after the
// workflow module is mounted.
type pluginNodeRuntime struct {
	runtime func() any
}

func (w pluginNodeRuntime) source() (hostplugin.WorkflowNodeExecutorSource, bool) {
	if w.runtime == nil {
		return nil, false
	}
	src, ok := w.runtime().(hostplugin.WorkflowNodeExecutorSource)
	return src, ok && src != nil
}

func (w pluginNodeRuntime) IsPluginNode(actionKey string) bool {
	src, ok := w.source()
	return ok && src.HasWorkflowNode(actionKey)
}

func (w pluginNodeRuntime) ExecutePluginNode(ctx context.Context, actionKey string, in PluginNodeInput) (string, map[string]interface{}, error) {
	src, ok := w.source()
	if !ok {
		return "", nil, errors.New("plugin runtime unavailable")
	}
	out, err := src.ExecuteWorkflowNode(ctx, actionKey, hostplugin.NodeExecInput{
		Key:           in.Key,
		Config:        in.Config,
		Msg:           in.Msg,
		EnvironmentID: in.EnvironmentID,
		UserID:        in.UserID,
		WorkflowID:    in.WorkflowID,
	})
	if err != nil {
		return "", nil, err
	}
	return out.Port, out.Msg, nil
}

// NewPluginNodeRuntime builds the executor that lets the workflow engine run nodes
// contributed by installed plugins; pluginRuntime yields the runtime, or nil before it loads.
func NewPluginNodeRuntime(pluginRuntime func() any) PluginNodeExecutor {
	return pluginNodeRuntime{runtime: pluginRuntime}
}
