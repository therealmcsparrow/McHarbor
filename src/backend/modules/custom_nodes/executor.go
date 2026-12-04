// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package customnodes

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"sync"
	"time"

	"github.com/dop251/goja"
)

// maxLogLines caps the number of log lines captured per execution.
const maxLogLines = 100

// maxScriptBytes caps a script's source; goja parses the whole text before running a line, so an
// unbounded script is memory the sandbox timeout never gets to interrupt.
const maxScriptBytes = 256 << 10

// maxResultBytes caps the JSON size of the msg a script hands on, which the workflow engine stores
// and passes to every later node.
const maxResultBytes = 1 << 20

// ErrScriptTooLarge is returned, before the VM is built, for a script above maxScriptBytes.
var ErrScriptTooLarge = errors.New("custom node script exceeds the size limit")

// ErrResultTooLarge is returned when a script's result encodes to more than maxResultBytes.
var ErrResultTooLarge = errors.New("custom node result exceeds the size limit")

// CheckScriptSize refuses a script above maxScriptBytes, so the save routes reject it as the runner would.
func CheckScriptSize(code string) error {
	if len(code) > maxScriptBytes {
		return ErrScriptTooLarge
	}
	return nil
}

const (
	customNodeScriptTimedOut      = "script timed out"
	customNodeScriptFailed        = "script execution failed"
	customNodeInvalidScriptResult = "script returned an invalid result"
	customNodeScriptTooLarge      = "script is too large"
	customNodeResultTooLarge      = "script result is too large"
)

// Executor runs custom node JavaScript in a sandboxed goja VM.
type Executor struct {
	service *Service
	logger  *slog.Logger
}

// NewExecutor creates a new custom node executor.
func NewExecutor(svc *Service, logger *slog.Logger) *Executor {
	return &Executor{service: svc, logger: logger}
}

// ExecResult is the output of running a custom node script.
type ExecResult struct {
	Port string
	Msg  map[string]interface{}
	Logs []string
}

// Execute runs the script for a custom node with the given config and message.
func (e *Executor) Execute(ctx context.Context, nodeKey string, config map[string]interface{}, msg map[string]interface{}, timeoutSec float64) (*ExecResult, error) {
	code, err := e.service.LoadCode(nodeKey)
	if err != nil {
		return nil, fmt.Errorf("loading script for %s: %w", nodeKey, err)
	}

	result, err := e.RunScript(ctx, code, config, msg, timeoutSec)
	if err != nil || result == nil || result.Port == "error" {
		return result, err
	}
	// A port the node never declared leads nowhere in the canvas, so a typo would silently end the branch.
	if ports, perr := e.service.OutputPorts(nodeKey); perr == nil && !slices.Contains(ports, result.Port) {
		e.logger.Warn("custom-nodes: script chose an undeclared output port", "node", nodeKey, "port", result.Port)
		return &ExecResult{
			Port: "error",
			Msg: map[string]interface{}{
				"payload": map[string]interface{}{"error": customNodeInvalidScriptResult},
			},
			Logs: result.Logs,
		}, nil
	}
	return result, nil
}

// RunScript executes arbitrary JavaScript code with config and msg inputs.
// Used by both custom node execution and the test endpoint.
func (e *Executor) RunScript(ctx context.Context, code string, config map[string]interface{}, msg map[string]interface{}, timeoutSec float64) (*ExecResult, error) {
	if timeoutSec <= 0 {
		timeoutSec = 10
	}
	if timeoutSec > 60 {
		timeoutSec = 60
	}
	timeout := time.Duration(timeoutSec * float64(time.Second))
	if err := CheckScriptSize(code); err != nil {
		return &ExecResult{
			Port: "error",
			Msg: map[string]interface{}{
				"payload": map[string]interface{}{"error": customNodeScriptTooLarge},
			},
		}, err
	}

	vm := goja.New()

	// Capture logs
	var mu sync.Mutex
	var logs []string
	addLog := func(level, message string) {
		mu.Lock()
		defer mu.Unlock()
		if len(logs) < maxLogLines {
			logs = append(logs, fmt.Sprintf("[%s] %s", level, message))
		}
	}

	var bindErr error
	bind := func(set func(string, interface{}) error, name string, v interface{}) {
		if err := set(name, v); err != nil && bindErr == nil {
			bindErr = fmt.Errorf("binding %s: %w", name, err)
		}
	}

	// Set up the node helper object
	nodeObj := vm.NewObject()
	bind(nodeObj.Set, "log", func(call goja.FunctionCall) goja.Value {
		addLog("info", formatArgs(call))
		return goja.Undefined()
	})
	bind(nodeObj.Set, "warn", func(call goja.FunctionCall) goja.Value {
		addLog("warn", formatArgs(call))
		return goja.Undefined()
	})
	bind(nodeObj.Set, "error", func(call goja.FunctionCall) goja.Value {
		addLog("error", formatArgs(call))
		return goja.Undefined()
	})

	// Set globals
	bind(vm.Set, "node", nodeObj)
	bind(vm.Set, "config", config)
	bind(vm.Set, "msg", msg)

	// console.log support
	consoleObj := vm.NewObject()
	bind(consoleObj.Set, "log", func(call goja.FunctionCall) goja.Value {
		addLog("info", formatArgs(call))
		return goja.Undefined()
	})
	bind(consoleObj.Set, "warn", func(call goja.FunctionCall) goja.Value {
		addLog("warn", formatArgs(call))
		return goja.Undefined()
	})
	bind(consoleObj.Set, "error", func(call goja.FunctionCall) goja.Value {
		addLog("error", formatArgs(call))
		return goja.Undefined()
	})
	bind(vm.Set, "console", consoleObj)
	if bindErr != nil {
		return nil, bindErr
	}

	// Timeout via context + interrupt
	execCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	// Interrupt the VM when context expires
	go func() {
		<-execCtx.Done()
		vm.Interrupt("execution timeout")
	}()

	// Wrap user code in an IIFE so return works
	wrapped := "(function() {\n" + code + "\n})()"

	val, err := vm.RunString(wrapped)
	if err != nil {
		var interrupted *goja.InterruptedError
		if errors.As(err, &interrupted) {
			return &ExecResult{
				Port: "error",
				Msg: map[string]interface{}{
					"payload": map[string]interface{}{"error": customNodeScriptTimedOut},
				},
				Logs: logs,
			}, fmt.Errorf("script interrupted: %s", interrupted.Value())
		}
		e.logger.Warn("custom-nodes: script execution failed", "error", err)
		return &ExecResult{
			Port: "error",
			Msg: map[string]interface{}{
				"payload": map[string]interface{}{"error": customNodeScriptFailed},
			},
			Logs: logs,
		}, fmt.Errorf("script error: %w", err)
	}

	// Parse the return value
	result, err := parseReturnValue(vm, val, msg)
	if err != nil {
		e.logger.Warn("custom-nodes: invalid script result", "error", err)
		return &ExecResult{
			Port: "error",
			Msg: map[string]interface{}{
				"payload": map[string]interface{}{"error": customNodeInvalidScriptResult},
			},
			Logs: logs,
		}, nil
	}

	if encoded, err := json.Marshal(result.Msg); err != nil || len(encoded) > maxResultBytes {
		e.logger.Warn("custom-nodes: script result refused", "bytes", len(encoded), "error", err)
		return &ExecResult{
			Port: "error",
			Msg: map[string]interface{}{
				"payload": map[string]interface{}{"error": customNodeResultTooLarge},
			},
			Logs: logs,
		}, ErrResultTooLarge
	}

	result.Logs = logs
	return result, nil
}

// IsCustomNode delegates to the service.
func (e *Executor) IsCustomNode(key string) bool {
	return e.service.IsCustomNode(key)
}

// parseReturnValue converts the goja return value to an ExecResult.
// Expected return: { port: "output", msg: {...} }
// If the script returns nothing, we use the (possibly modified) msg global.
func parseReturnValue(vm *goja.Runtime, val goja.Value, originalMsg map[string]interface{}) (*ExecResult, error) {
	if val == nil || goja.IsUndefined(val) || goja.IsNull(val) {
		// Script didn't return anything — use the msg global (which may have been mutated)
		msgVal := vm.Get("msg")
		updatedMsg := exportValue(msgVal)
		if m, ok := updatedMsg.(map[string]interface{}); ok {
			return &ExecResult{Port: "output", Msg: m}, nil
		}
		return &ExecResult{Port: "output", Msg: originalMsg}, nil
	}

	exported := exportValue(val)

	// If return value is a map with "port" and "msg" keys
	if m, ok := exported.(map[string]interface{}); ok {
		port, _ := m["port"].(string)
		if port == "" {
			port = "output"
		}

		msgVal, hasMsgKey := m["msg"]
		if hasMsgKey {
			if msgMap, ok := msgVal.(map[string]interface{}); ok {
				return &ExecResult{Port: port, Msg: msgMap}, nil
			}
		}

		// Return value is a plain object — treat as the msg itself
		return &ExecResult{Port: port, Msg: m}, nil
	}

	return nil, fmt.Errorf("script must return an object with {port, msg} or modify msg directly")
}

// exportValue converts a goja value to a native Go value.
func exportValue(val goja.Value) interface{} {
	if val == nil || goja.IsUndefined(val) || goja.IsNull(val) {
		return nil
	}

	exported := val.Export()

	// goja returns map[string]interface{} for objects, []interface{} for arrays,
	// but nested objects may still be goja types. Round-trip through JSON to normalize.
	data, err := json.Marshal(exported)
	if err != nil {
		return exported
	}

	var normalized interface{}
	if err := json.Unmarshal(data, &normalized); err != nil {
		return exported
	}

	return normalized
}

// formatArgs converts goja function call arguments to a log-friendly string.
func formatArgs(call goja.FunctionCall) string {
	parts := make([]string, 0, len(call.Arguments))
	for _, arg := range call.Arguments {
		switch {
		case goja.IsUndefined(arg):
			parts = append(parts, "undefined")
		case goja.IsNull(arg):
			parts = append(parts, "null")
		default:
			exported := arg.Export()
			data, err := json.Marshal(exported)
			if err != nil {
				parts = append(parts, fmt.Sprintf("%v", exported))
			} else {
				parts = append(parts, string(data))
			}
		}
	}
	result := ""
	for i, p := range parts {
		if i > 0 {
			result += " "
		}
		result += p
	}
	return result
}
