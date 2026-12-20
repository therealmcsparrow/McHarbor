// Copyright (c) 2026 McSparrow. All rights reserved.
// McHarbor is licensed under the McHarbor License. See LICENSE for details.

package stacks

import (
	"bytes"
	"context"
	"errors"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Bounds of the live deploy output. A deploy keeps at most deployOutputCap bytes, dropping the
// oldest; a finished deploy stays readable for deployRunRetention so a viewer that reconnects
// still gets its end, and at most deployRunsKept finished deploys are kept.
const (
	deployOutputCap    = 256 << 10
	deployOutputChunk  = 32 << 10
	deployRunRetention = 15 * time.Minute
	deployRunsKept     = 64
	// scrubLineMax flushes a line that never ends, so a progress bar without newlines still shows.
	scrubLineMax = 8 << 10
)

// deployCancelGrace is how long a cancelled compose gets after SIGTERM before its group is
// killed; a variable only so a test can wait less.
var deployCancelGrace = 10 * time.Second

// noticeAgentNoStream is the notice of a deploy on an agent too old to stream compose output; the
// viewer translates it.
const noticeAgentNoStream = "agent_no_stream"

// errDeployCancelled is the cause a cancelled deploy's context ends with, which is how compose
// tells a cancel from its own timeout.
var errDeployCancelled = errors.New("stacks: the deploy was cancelled")

// ErrDeployNotRunning is returned when a cancel names a deploy this server is not running: it
// already ended, or it runs on another node.
var ErrDeployNotRunning = errors.New("stacks: the deploy is not running on this server")

// deployOutput is the bounded, append-only output of one deploy, addressed by absolute byte
// offsets so a reader can resume where it stopped. Bytes before base were dropped.
type deployOutput struct {
	mu   sync.Mutex
	buf  []byte
	base int64
	done bool
	wake chan struct{}
}

func newDeployOutput() *deployOutput { return &deployOutput{wake: make(chan struct{})} }

// Write appends p; it never fails.
func (o *deployOutput) Write(p []byte) (int, error) {
	o.add(p)
	return len(p), nil
}

// add appends p, drops the oldest bytes past the cap on a rune boundary and wakes readers.
func (o *deployOutput) add(p []byte) {
	if len(p) == 0 {
		return
	}
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.done {
		return
	}
	o.buf = append(o.buf, p...)
	if over := len(o.buf) - deployOutputCap; over > 0 {
		for over < len(o.buf) && !utf8.RuneStart(o.buf[over]) {
			over++
		}
		o.buf = append([]byte(nil), o.buf[over:]...)
		o.base += int64(over)
	}
	o.signal()
}

func (o *deployOutput) signal() {
	close(o.wake)
	o.wake = make(chan struct{})
}

func (o *deployOutput) close() {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.done {
		return
	}
	o.done = true
	o.signal()
}

// outputSlice is what a reader gets from read: data from Offset up to Next, whether bytes it
// asked for were already dropped, whether the output has ended, and a channel that closes on
// the next write.
type outputSlice struct {
	Data      []byte
	Offset    int64
	Next      int64
	Truncated bool
	Done      bool
	Wake      <-chan struct{}
}

// read returns at most deployOutputChunk bytes from offset from. An offset before the oldest
// kept byte resumes at it and reports Truncated; one past the end resumes at the end.
func (o *deployOutput) read(from int64) outputSlice {
	o.mu.Lock()
	defer o.mu.Unlock()
	end := o.base + int64(len(o.buf))
	s := outputSlice{Done: o.done, Wake: o.wake}
	if from < o.base {
		s.Truncated = from >= 0 && o.base > 0
		from = o.base
	}
	if from > end {
		from = end
	}
	start := int(from - o.base)
	stop := min(len(o.buf), start+deployOutputChunk)
	for stop < len(o.buf) && stop > start && !utf8.RuneStart(o.buf[stop]) {
		stop--
	}
	s.Data = append([]byte(nil), o.buf[start:stop]...)
	s.Offset = from
	s.Next = from + int64(stop-start)
	// Done only once the reader has everything, so a reader never stops short of the end.
	s.Done = s.Done && s.Next == end
	return s
}

// deployRun is a deploy this server is running or ran lately: its output and how to stop it.
type deployRun struct {
	ID            string
	StackID       string
	StackName     string
	EnvironmentID string
	Action        string
	out           *deployOutput

	mu          sync.Mutex
	cancel      context.CancelCauseFunc
	cancelled   bool
	cancelledBy string
	status      string
	notice      string
	finished    time.Time
}

func newDeployRun(id, stackID, stackName, envID, action, status string) *deployRun {
	return &deployRun{ID: id, StackID: stackID, StackName: stackName, EnvironmentID: envID, Action: action, status: status, out: newDeployOutput()}
}

// attach hands the run the function that ends its context; a cancel that came first fires now.
func (r *deployRun) attach(cancel context.CancelCauseFunc) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.cancel = cancel
	fire := r.cancelled
	r.mu.Unlock()
	if fire {
		cancel(errDeployCancelled)
	}
}

// requestCancel marks the run cancelled by actor and ends its context. It reports false for a
// run that already finished or was already cancelled.
func (r *deployRun) requestCancel(actor string) bool {
	r.mu.Lock()
	if r.cancelled || !r.finished.IsZero() {
		r.mu.Unlock()
		return false
	}
	r.cancelled, r.cancelledBy = true, actor
	cancel := r.cancel
	r.mu.Unlock()
	writeNote(r.out, "cancel requested by "+actor)
	if cancel != nil {
		cancel(errDeployCancelled)
	}
	return true
}

func (r *deployRun) isCancelled() (bool, string) {
	if r == nil {
		return false, ""
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.cancelled, r.cancelledBy
}

func (r *deployRun) setStatus(status string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.status = status
	r.mu.Unlock()
}

// setNotice records a note the viewer shows above the output, such as an agent too old to stream.
func (r *deployRun) setNotice(code string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	r.notice = code
	r.mu.Unlock()
}

// finish records the deploy's final status and ends its output.
func (r *deployRun) finish(status string) {
	if r == nil {
		return
	}
	r.mu.Lock()
	if r.finished.IsZero() {
		r.status = status
		r.finished = time.Now()
	}
	r.mu.Unlock()
	r.out.close()
}

// DeployRunState is what a viewer knows about a deploy besides its output.
type DeployRunState struct {
	DeployID    string `json:"deployId"`
	Status      string `json:"status"`
	Cancelled   bool   `json:"cancelled"`
	CancelledBy string `json:"cancelledBy,omitempty"`
	Notice      string `json:"notice,omitempty"`
	Finished    bool   `json:"finished"`
}

func (r *deployRun) state() DeployRunState {
	r.mu.Lock()
	defer r.mu.Unlock()
	return DeployRunState{DeployID: r.ID, Status: r.status, Cancelled: r.cancelled, CancelledBy: r.cancelledBy, Notice: r.notice, Finished: !r.finished.IsZero()}
}

// writeNote puts a McHarbor line into the output, set apart from what compose printed.
func writeNote(w *deployOutput, text string) {
	if w == nil {
		return
	}
	w.add([]byte("[mcharbor] " + text + "\n"))
}

type deployRunKey struct{}

func withDeployRun(ctx context.Context, r *deployRun) context.Context {
	return context.WithValue(ctx, deployRunKey{}, r)
}

func deployRunFrom(ctx context.Context) *deployRun {
	r, _ := ctx.Value(deployRunKey{}).(*deployRun)
	return r
}

// scrubWriter passes compose output on line by line with the run's secret values replaced, so
// a value is never split across two writes where scrubbing could not see it whole.
type scrubWriter struct {
	dst     *deployOutput
	secrets map[string]string
	pending []byte
	wrote   bool
}

func (w *scrubWriter) Write(p []byte) (int, error) {
	w.push(p)
	return len(p), nil
}

// push buffers p and passes on every complete line, or a line past scrubLineMax as it is.
func (w *scrubWriter) push(p []byte) {
	w.pending = append(w.pending, p...)
	cut := bytes.LastIndexByte(w.pending, '\n')
	if cut < 0 && len(w.pending) < scrubLineMax {
		return
	}
	if cut < 0 {
		cut = len(w.pending) - 1
	}
	w.emit(w.pending[:cut+1])
	w.pending = append(w.pending[:0], w.pending[cut+1:]...)
}

// flush passes on what is left, ending it with a newline.
func (w *scrubWriter) flush() {
	if len(w.pending) == 0 {
		return
	}
	if w.pending[len(w.pending)-1] != '\n' {
		w.pending = append(w.pending, '\n')
	}
	w.emit(w.pending)
	w.pending = w.pending[:0]
}

func (w *scrubWriter) emit(b []byte) {
	if len(b) == 0 {
		return
	}
	w.wrote = true
	w.dst.add([]byte(scrubComposeOutput(string(b), w.secrets)))
}

// lockedWriter serialises the two writers compose's stdout and stderr copy into.
type lockedWriter struct {
	mu sync.Mutex
	w  *scrubWriter
}

func (l *lockedWriter) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.w.Write(p)
}

func (l *lockedWriter) flush() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.w.flush()
	return l.w.wrote
}

// sink returns the writer one compose command's output goes to, or nil outside a deploy. The
// header line names the command the way an operator would type it.
func (r *deployRun) sink(args []string, secrets map[string]string) *lockedWriter {
	if r == nil {
		return nil
	}
	writeNote(r.out, "docker compose "+strings.Join(args, " "))
	return &lockedWriter{w: &scrubWriter{dst: r.out, secrets: secrets}}
}

// addRun records a run and forgets finished runs past their retention or past the cap.
func (h *DeployHub) addRun(r *deployRun) {
	if h == nil || r == nil {
		return
	}
	h.runsMu.Lock()
	defer h.runsMu.Unlock()
	if h.runs == nil {
		h.runs = map[string]*deployRun{}
	}
	h.runs[r.ID] = r
	h.pruneRunsLocked(time.Now())
}

func (h *DeployHub) pruneRunsLocked(now time.Time) {
	type ended struct {
		id string
		at time.Time
	}
	var finished []ended
	for id, r := range h.runs {
		r.mu.Lock()
		at := r.finished
		r.mu.Unlock()
		if at.IsZero() {
			continue
		}
		if now.Sub(at) > deployRunRetention {
			delete(h.runs, id)
			continue
		}
		finished = append(finished, ended{id: id, at: at})
	}
	if over := len(finished) - deployRunsKept; over > 0 {
		sort.Slice(finished, func(i, j int) bool { return finished[i].at.Before(finished[j].at) })
		for _, e := range finished[:over] {
			delete(h.runs, e.id)
		}
	}
}

// lookupRun returns the run with id, or nil when this server has none.
func (h *DeployHub) lookupRun(id string) *deployRun {
	if h == nil {
		return nil
	}
	h.runsMu.Lock()
	defer h.runsMu.Unlock()
	return h.runs[id]
}

// note writes a McHarbor line into the run's output; a nil run has nowhere to write it.
func (r *deployRun) note(text string) {
	if r != nil {
		writeNote(r.out, text)
	}
}

// writeString passes on a chunk of output that arrived as text, as an agent frame does.
func (l *lockedWriter) writeString(s string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.w.push([]byte(s))
}
