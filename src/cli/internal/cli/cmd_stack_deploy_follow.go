// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"time"

	"github.com/spf13/cobra"
)

// deployInFlight reports whether a deploy history status is one that still runs.
func deployInFlight(status string) bool { return status == "before_hook" || status == "deploying" }

// deployOutputGone is the code the server answers when it holds no output for a deploy.
const deployOutputGone = "err.stack.deploy_output_unavailable"

// stackDeploys reads the stack's deploy history, newest first.
func (g *globals) stackDeploys(cmd *cobra.Command, name string) ([]map[string]any, error) {
	v, err := g.fetch(cmd, "stacksDeployHistory", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.rawGet(ctx, "/api/stacks/"+url.PathEscape(name)+"/deploys", a.stackQuery(), map[string]string{"Accept": jsonContent})
	})
	if err != nil {
		return nil, err
	}
	return listItems(v), nil
}

// newDeployID returns the newest deploy not in seen, or "".
func newDeployID(deploys []map[string]any, seen map[string]bool) string {
	for _, rec := range deploys {
		if id := lookupString(rec, "id"); id != "" && !seen[id] {
			return id
		}
	}
	return ""
}

// readDeployOutput reads one chunk of the deploy's output from offset.
func (g *globals) readDeployOutput(cmd *cobra.Command, name, id string, offset int64) (any, error) {
	return g.fetch(cmd, "stacksDeployOutput", func(ctx context.Context, a *API) (*http.Response, error) {
		q := a.stackQuery()
		if q == nil {
			q = url.Values{}
		}
		q.Set("offset", strconv.FormatInt(offset, 10))
		return a.rawGet(ctx, "/api/stacks/"+url.PathEscape(name)+"/deploys/"+url.PathEscape(id)+"/output", q, map[string]string{"Accept": jsonContent})
	})
}

// asOffset reads the chunk's next offset; the CLI decodes numbers as json.Number.
func asOffset(v any) int64 {
	switch n := lookup(v, "next").(type) {
	case json.Number:
		if i, err := n.Int64(); err == nil {
			return i
		}
	case float64:
		return int64(n)
	}
	return 0
}

// chunkData is the chunk's output as sent; lookupString would trim its line ends.
func chunkData(v any) string {
	s, _ := lookup(v, "data").(string)
	return s
}

// runStackDeployFollow runs a deploy action and prints compose's output while it runs, to stdout
// in table mode and to stderr otherwise so stdout stays the outcome. The deploy request runs
// beside the follower: a stack without a hook answers it only when compose has finished. The
// deploy is found as the newest history row that was not there before the request.
func (g *globals) runStackDeployFollow(cmd *cobra.Command, op string, risk Risk, action, name string, call apiCall) error {
	p, err := g.printer()
	if err != nil {
		return err
	}
	if err := g.confirm(risk, action, name); err != nil {
		return err
	}
	before, err := g.stackDeploys(cmd, name)
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, rec := range before {
		seen[lookupString(rec, "id")] = true
	}
	out := cmd.OutOrStdout()
	if p.format != "table" {
		out = cmd.ErrOrStderr()
	}

	type posted struct {
		v   any
		err error
	}
	done := make(chan posted, 1)
	// goroutine lifecycle: it ends when the deploy request returns; done is buffered so it never blocks.
	go func() {
		v, err := g.fetch(cmd, op, call)
		done <- posted{v, err}
	}()

	var res *posted
	id, offset := "", int64(0)
	for {
		if res == nil {
			select {
			case r := <-done:
				res = &r
				if r.err != nil {
					return r.err
				}
				if id == "" {
					id = lookupString(r.v, "deployId")
				}
			default:
			}
		}
		if id == "" {
			deploys, err := g.stackDeploys(cmd, name)
			if err != nil {
				return err
			}
			id = newDeployID(deploys, seen)
			if id == "" && res != nil {
				// The request ended without a deploy of its own (nothing to deploy): nothing to follow.
				p.Message("%s: %s", name, pastTense(action))
				return nil
			}
		}
		if id != "" {
			chunk, err := g.readDeployOutput(cmd, name, id, offset)
			var apiErr *Error
			if errors.As(err, &apiErr) && apiErr.ServerCode == deployOutputGone {
				p.Message("the output of deploy %s is not available on this server; following its outcome instead", id)
				break
			}
			if err != nil {
				return err
			}
			data := chunkData(chunk)
			if data != "" {
				if _, werr := io.WriteString(out, data); werr != nil {
					return fmt.Errorf("writing deploy output: %w", werr)
				}
			}
			offset = asOffset(chunk)
			if lookup(chunk, "done") == true {
				break
			}
			if data != "" {
				continue // more may be waiting
			}
		}
		select {
		case <-cmd.Context().Done():
			return &Error{Code: ExitTimeout, Message: fmt.Sprintf("stopped following deploy %s; it keeps running on the server (cancel it with `stack cancel-deploy %s %s`)", id, name, id)}
		case <-time.After(pollInterval):
		}
	}
	if res == nil {
		r := <-done
		if r.err != nil {
			return r.err
		}
	}
	rec, err := g.followDeploy(cmd, name, id)
	if err != nil {
		return err
	}
	if p.format != "table" {
		if err := p.Object(rec, nil); err != nil {
			return err
		}
	} else if lookupString(rec, "status") == "succeeded" {
		p.Message("%s: %s", name, pastTense(action))
	}
	return deployOutcome(name, rec)
}

// runStackCancelDeploy cancels a running deploy of the stack: the one named, or the newest one
// still running.
func (g *globals) runStackCancelDeploy(cmd *cobra.Command, name, id string) error {
	if id == "" {
		deploys, err := g.stackDeploys(cmd, name)
		if err != nil {
			return err
		}
		for _, rec := range deploys {
			if deployInFlight(lookupString(rec, "status")) {
				id = lookupString(rec, "id")
				break
			}
		}
		if id == "" {
			return &Error{Code: ExitConflict, Message: fmt.Sprintf("no deploy of %s is running", name)}
		}
	}
	return g.runAction(cmd, "stacksCancelDeploy", Disruptive, "cancel-deploy", name+" (deploy "+id+")", func(ctx context.Context, a *API) (*http.Response, error) {
		return a.c.StacksCancelDeploy(ctx, name, id)
	})
}

func newStackCancelDeployCmd(g *globals) *cobra.Command {
	return &cobra.Command{
		Use:   "cancel-deploy <name> [deploy-id]",
		Short: "Cancel a running deploy of a stack (the newest running one when no id is given); compose is stopped where it is",
		Args:  cobra.RangeArgs(1, 2),
		RunE: func(cmd *cobra.Command, args []string) error {
			id := ""
			if len(args) == 2 {
				id = args[1]
			}
			return g.runStackCancelDeploy(cmd, args[0], id)
		},
	}
}
