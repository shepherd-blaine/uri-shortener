package storage_test

import (
	"sync"
	"testing"

	"uri-shortener/internal/storage"
)

func TestConcurrentAccess(t *testing.T) {
	store := storage.NewMemory()
	const count = 100
	var wg sync.WaitGroup
	for i := 0; i < count; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			link := store.Save("user", "https://example.com")
			if original, ok := store.Get(link.ID); !ok || original != link.OriginalURL {
				t.Errorf("saved URL was not found: %+v", link)
			}
			store.List("user")
		}()
	}
	wg.Wait()

	links := store.List("user")
	if len(links) != count {
		t.Fatalf("expected %d links, got %d", count, len(links))
	}
	seen := make(map[string]bool)
	for _, link := range links {
		if seen[link.ID] {
			t.Fatalf("duplicate short ID: %s", link.ID)
		}
		seen[link.ID] = true
	}
	links[0].OriginalURL = "changed"
	if store.List("user")[0].OriginalURL == "changed" {
		t.Fatal("changing the returned list must not change storage")
	}
}
