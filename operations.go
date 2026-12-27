package main

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"
)

type Operation struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Status     string   `json:"status"`
	Error      string   `json:"error,omitempty"`
	CreatedAt  int64    `json:"createdAt"`
	FinishedAt int64    `json:"finishedAt,omitempty"`
	Logs       []string `json:"logs"`
}

type operationWarning struct{ message string }

func (e *operationWarning) Error() string { return e.message }

func warningErr(message string) error { return &operationWarning{message: message} }

var ops = struct {
	sync.Mutex
	items map[string]*Operation
	order []string
}{items: map[string]*Operation{}}

func startOperation(kind string, fn func(logger) error) Operation {
	op := &Operation{ID: fmt.Sprintf("%d", time.Now().UnixNano()), Kind: kind, Status: "running", CreatedAt: time.Now().UnixMilli()}
	ops.Lock()
	ops.items[op.ID] = op
	ops.order = append([]string{op.ID}, ops.order...)
	if len(ops.order) > 80 {
		delete(ops.items, ops.order[len(ops.order)-1])
		ops.order = ops.order[:80]
	}
	ops.Unlock()
	log := func(format string, args ...any) {
		line := fmt.Sprintf(format, args...)
		ops.Lock()
		op.Logs = append(op.Logs, line)
		if len(op.Logs) > 1200 {
			op.Logs = op.Logs[len(op.Logs)-1200:]
		}
		ops.Unlock()
	}
	initial := *op
	go func() {
		err := fn(log)
		ops.Lock()
		defer ops.Unlock()
		op.FinishedAt = time.Now().UnixMilli()
		var warning *operationWarning
		if errors.As(err, &warning) {
			op.Status = "warning"
			op.Error = err.Error()
			op.Logs = append(op.Logs, "WARNING: "+err.Error())
		} else if err != nil {
			op.Status = "failed"
			op.Error = err.Error()
			op.Logs = append(op.Logs, "ERROR: "+err.Error())
		} else {
			op.Status = "done"
		}
	}()
	return initial
}

func getOperation(id string) (Operation, bool) {
	ops.Lock()
	defer ops.Unlock()
	op, ok := ops.items[id]
	if !ok {
		return Operation{}, false
	}
	copyLogs := append([]string{}, op.Logs...)
	out := *op
	out.Logs = copyLogs
	return out, true
}

func listOperations() []Operation {
	ops.Lock()
	defer ops.Unlock()
	out := make([]Operation, 0, len(ops.order))
	for _, id := range ops.order {
		if op := ops.items[id]; op != nil {
			copyLogs := append([]string{}, op.Logs...)
			v := *op
			v.Logs = copyLogs
			out = append(out, v)
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].CreatedAt > out[j].CreatedAt })
	return out
}
