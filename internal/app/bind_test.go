package app

import (
	"reflect"
	"testing"

	"yanta/internal/document"
	"yanta/internal/system"
	"yanta/internal/tag"
)

func TestBindings_NoWiringSetters(t *testing.T) {
	forbidden := map[string]bool{
		"SetGitLock":           true,
		"SetDBPath":            true,
		"SetIndexer":           true,
		"SetWatcher":           true,
		"SetSyncNotifier":      true,
		"ReindexAfterSyncPull": true,
	}
	b := &Bindings{System: &system.Service{}, Documents: &document.Service{}, Tags: &tag.Service{}}
	for _, v := range b.Bind() {
		typ := reflect.TypeOf(v)
		for i := 0; i < typ.NumMethod(); i++ {
			if name := typ.Method(i).Name; forbidden[name] {
				t.Errorf("%s exposes %s to the webview", typ, name)
			}
		}
	}
}
