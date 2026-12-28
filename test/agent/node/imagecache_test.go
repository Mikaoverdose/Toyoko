package node_test

import (
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"toyoko/internal/agent/node"
)

// imageDaemon is a fake Docker whose only image has the tag app:<version>.
type imageDaemon struct {
	version atomic.Int32
	lists   atomic.Int32
	// events are sent to the watcher; closing it ends the stream.
	events chan string
	// onList runs after the list was made and before it is sent.
	onList func()
}

func (f *imageDaemon) start(t *testing.T) *node.Docker {
	t.Helper()
	f.events = make(chan string)
	return newDocker(t, map[string]http.HandlerFunc{
		"/containers/json": writeJSON(`[]`),
		"/images/json": func(w http.ResponseWriter, r *http.Request) {
			f.lists.Add(1)
			body := fmt.Sprintf(`[{"Id":"sha256:a","RepoTags":["app:%d"]}]`, f.version.Load())
			if f.onList != nil {
				f.onList()
			}
			writeJSON(body)(w, r)
		},
		"/events": func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			w.(http.Flusher).Flush()
			for {
				select {
				case <-r.Context().Done():
					return
				case event, ok := <-f.events:
					if !ok {
						return
					}
					fmt.Fprintln(w, event)
					w.(http.Flusher).Flush()
				}
			}
		},
	})
}

const tagged = `{"Type":"image","Action":"tag"}`

func watch(t *testing.T, d *node.Docker) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		d.WatchImages(ctx, slog.New(slog.DiscardHandler))
	}()
	t.Cleanup(func() { cancel(); <-done })
}

func tag(t *testing.T, d *node.Docker) string {
	t.Helper()
	images, err := d.Images(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	return images[0].Tags[0]
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for deadline := time.Now().Add(5 * time.Second); !ok(); time.Sleep(time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("timed out waiting until " + what)
		}
	}
}

// reused reports whether listing images again needed no work from Docker.
func (f *imageDaemon) reused(t *testing.T, d *node.Docker) bool {
	tag(t, d)
	before := f.lists.Load()
	tag(t, d)
	return f.lists.Load() == before
}

// Every app page needs the image list, and Docker is slow to make it. But an
// update badge that stays after pulling, or never shows, is worse than slow.
func TestImageListIsReusedUntilAnImageChanges(t *testing.T) {
	f := &imageDaemon{}
	d := f.start(t)
	watch(t, d)
	eventually(t, "the list is reused", func() bool { return f.reused(t, d) })

	f.version.Store(1)
	f.events <- tagged
	eventually(t, "the changed image shows", func() bool { return tag(t, d) == "app:1" })
	if !f.reused(t, d) {
		t.Error("the list is not reused after a change")
	}
}

// The page lists images right after deleting some, which can be before Docker
// announces it. They must not show up again.
func TestImageListIsNotReusedAfterPrune(t *testing.T) {
	f := &imageDaemon{}
	d := f.start(t)
	watch(t, d)
	eventually(t, "the list is reused", func() bool { return f.reused(t, d) })
	f.version.Store(1)
	if _, err := d.PruneImages(context.Background(), nil); err != nil {
		t.Fatal(err)
	}
	if got := tag(t, d); got != "app:1" {
		t.Errorf("tag = %s, want app:1: the list from before the prune was used", got)
	}
}

// Without events nobody would notice that a kept list is outdated.
func TestImageListIsNotReusedUnwatched(t *testing.T) {
	f := &imageDaemon{}
	d := f.start(t)
	if f.reused(t, d) {
		t.Error("the list was reused before watching for changes")
	}
	watch(t, d)
	eventually(t, "the list is reused", func() bool { return f.reused(t, d) })
	close(f.events)
	eventually(t, "the list is not reused after the events ended", func() bool { return !f.reused(t, d) })
}

// A list that was on its way while an image changed is already outdated.
func TestImageListFromBeforeAChangeIsNotKept(t *testing.T) {
	f := &imageDaemon{}
	d := f.start(t)
	watch(t, d)
	eventually(t, "the list is reused", func() bool { return f.reused(t, d) })

	listing, answer := make(chan struct{}), make(chan struct{})
	var once atomic.Bool
	f.onList = func() {
		if once.CompareAndSwap(false, true) {
			close(listing)
			<-answer
		}
	}
	f.events <- tagged // drops the kept list
	slow := make(chan struct{})
	go func() {
		defer close(slow)
		for !once.Load() && t.Context().Err() == nil {
			if _, err := d.Images(context.Background()); err != nil {
				t.Error(err)
				return
			}
		}
	}()
	select {
	case <-listing:
	case <-time.After(5 * time.Second):
		t.Fatal("images were not listed again after a change")
	}
	f.version.Store(1)
	f.events <- tagged
	// The second send is taken only after the first was written out, and the
	// watcher needs a moment to read them.
	f.events <- tagged
	time.Sleep(50 * time.Millisecond)
	close(answer)
	<-slow
	eventually(t, "the outdated list is gone", func() bool { return tag(t, d) == "app:1" })
}
