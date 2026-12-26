// Package pdfguard runs pdfcpu on files people upload. A small PDF can decode
// to gigabytes, which would take the whole server down, so every job gets
// strict decode limits, runs alone, and is stopped when memory grows too far.
package pdfguard

import (
	"context"
	"errors"
	"fmt"
	"runtime"
	"runtime/metrics"
	"sync/atomic"
	"time"

	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"

	"github.com/productexit/productexit/server/internal/gate"
)

const (
	maxDecode  = 16 << 20 // one decoded stream, or one page's content
	maxStream  = 60 << 20 // one stream as stored; larger than any upload
	maxGrowth  = 200 << 20
	maxRun     = 45 * time.Second
	pollEvery  = 10 * time.Millisecond
	maxObjects = 500_000
)

// ErrTooLarge means the file needs more memory or time than a document should.
var ErrTooLarge = errors.New("the PDF is too complex to process")

var jobs = gate.New(1, 20*time.Second)

// Conf is pdfcpu's configuration with limits that suit documents.
func Conf() *model.Configuration {
	c := model.NewStatelessConfiguration()
	c.Limits.MaxDecodeBytes = maxDecode
	c.Limits.MaxStreamBytes = maxStream
	c.Limits.MaxImageBytes = maxDecode
	c.Limits.MaxObjectBytes = maxDecode
	c.Limits.MaxObjectCount = maxObjects
	c.Limits.MaxXRefEntries = maxObjects
	c.Limits.MaxObjectStreamCount = 100_000
	return c
}

// Run calls fn when no other PDF job is running. fn must pass its context on to
// pdfcpu, which stops between objects when it ends. A panic is returned as an
// error. Never call Run inside Run.
func Run(ctx context.Context, fn func(context.Context) error) (err error) {
	leave, err := jobs.Enter(ctx)
	if err != nil {
		return err
	}
	defer leave()
	// The next job, and everything else, gets this one's memory back.
	defer runtime.GC()

	run, cancel := context.WithTimeout(ctx, maxRun)
	defer cancel()
	var tooLarge atomic.Bool
	runtime.GC()
	base := heap()
	done := make(chan struct{})
	watching := make(chan struct{})
	go func() {
		defer close(watching)
		tick := time.NewTicker(pollEvery)
		defer tick.Stop()
		for {
			select {
			case <-done:
				return
			case <-tick.C:
			}
			// Password hashes and image decoding that started meanwhile aren't
			// this file's doing.
			limit := func() uint64 { return base + maxGrowth + uint64(max(0, gate.Held())) } //nolint:gosec // not negative
			if heap() < limit() {
				continue
			}
			// Much of it may be garbage.
			runtime.GC()
			if heap() >= limit() {
				tooLarge.Store(true)
				cancel()
				return
			}
		}
	}()
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("pdf library panicked: %v", p)
		}
		close(done)
		<-watching
		if tooLarge.Load() || (err != nil && ctx.Err() == nil && run.Err() != nil) {
			err = ErrTooLarge
		}
	}()
	return fn(run)
}

func heap() uint64 {
	s := []metrics.Sample{{Name: "/memory/classes/heap/objects:bytes"}}
	metrics.Read(s)
	return s[0].Value.Uint64()
}
