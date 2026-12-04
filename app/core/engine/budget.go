package engine

import (
	"errors"
	"fmt"
	"io"
	"text/template"
	"text/template/parse"
)

// ErrOutputLimit is wrapped by the error an execution returns when the
// engine's executions write more than the WithOutputLimit cap.
var ErrOutputLimit = errors.New("template output limit exceeded")

// WithStepCheck makes every template execution call check at the start of
// each template and partial, and at the start of each range iteration. When
// check returns an error, the execution stops and returns it, wrapped. Use it
// to stop a template that loops for a long time inside one file, for example
// on a step budget or a done context.
//
// check runs on the executing goroutine. It must be safe for concurrent use
// when executions on one Engine run concurrently.
func WithStepCheck(check func() error) Option {
	return func(c *config) {
		c.stepCheck = check
	}
}

// WithOutputLimit caps the bytes that Render and TmplString write, summed
// over every execution on the engine. Past the cap, the execution stops with
// an error that wraps ErrOutputLimit. n <= 0 means no cap. Output that a
// partial builds counts once, when its caller writes it.
func WithOutputLimit(n int64) Option {
	return func(c *config) {
		c.maxOutput = n
	}
}

// stepFuncName starts with an underscore so it cannot collide with a sprig
// or user function name in practice. Templates can call it; it only checks.
const stepFuncName = "_scaffoldStep"

func (e *Engine) stepFunc() (string, error) {
	return "", e.stepCheck()
}

// instrument puts a step call at the start of every template root and range
// body of tmpl. text/template has no execution hook, and a range over a big
// number or nested ranges never calls a function or writes output, so the
// call has to live in the parse tree.
func (e *Engine) instrument(tmpl *template.Template) {
	if e.stepCheck == nil {
		return
	}
	for _, t := range tmpl.Templates() {
		if t.Tree == nil || t.Root == nil {
			continue
		}
		instrumentList(t.Root)
		// Once per execution of each template, so partials and {{template}}
		// calls count as steps too.
		prependStep(t.Root, t.Root.Position())
	}
}

func instrumentList(list *parse.ListNode) {
	if list == nil {
		return
	}
	for _, n := range list.Nodes {
		switch n := n.(type) {
		case *parse.IfNode:
			instrumentList(n.List)
			instrumentList(n.ElseList)
		case *parse.WithNode:
			instrumentList(n.List)
			instrumentList(n.ElseList)
		case *parse.RangeNode:
			instrumentList(n.List)
			instrumentList(n.ElseList)
			prependStep(n.List, n.Position())
		case *parse.ListNode:
			instrumentList(n)
		}
	}
}

func prependStep(list *parse.ListNode, pos parse.Pos) {
	if list == nil {
		return
	}
	ident := parse.NewIdentifier(stepFuncName).SetPos(pos)
	cmd := &parse.CommandNode{NodeType: parse.NodeCommand, Pos: pos, Args: []parse.Node{ident}}
	pipe := &parse.PipeNode{NodeType: parse.NodePipe, Pos: pos, Cmds: []*parse.CommandNode{cmd}}
	action := &parse.ActionNode{NodeType: parse.NodeAction, Pos: pos, Pipe: pipe}
	list.Nodes = append([]parse.Node{action}, list.Nodes...)
}

type limitWriter struct {
	w io.Writer
	e *Engine
}

func (l limitWriter) Write(p []byte) (int, error) {
	if l.e.written.Add(int64(len(p))) > l.e.maxOutput {
		return 0, fmt.Errorf("%w: more than %d bytes", ErrOutputLimit, l.e.maxOutput)
	}
	return l.w.Write(p)
}

// Written returns the bytes counted against the WithOutputLimit cap so far,
// including the write that went past it. It is 0 when the engine has no cap.
func (e *Engine) Written() int64 {
	return e.written.Load()
}

func (e *Engine) limit(w io.Writer) io.Writer {
	if e.maxOutput <= 0 {
		return w
	}
	return limitWriter{w: w, e: e}
}
