package storage_test

import (
	"fmt"
	"sync"
	"testing"

	"uri-shortener/internal/storage"
)

func TestBase62IDs(t *testing.T) {
	store := storage.NewMemory()

	expected := map[int]string{
		100:  "1C",
		101:  "1D",
		123:  "1Z",
		124:  "20",
		134:  "2a",
		159:  "2z",
		160:  "2A",
		185:  "2Z",
		186:  "30",
		3843: "ZZ",
		3844: "100",
	}

	for value := 100; value <= 3844; value++ {
		original := fmt.Sprintf("https://example.com/%d", value)
		link := store.Save("user", original)

		want, check := expected[value]
		if !check {
			continue
		}

		if link.ID != want {
			t.Fatalf("counter %d: expected ID %q, got %q", value, want, link.ID)
		}

		if got, ok := store.Get(want); !ok || got != original {
			t.Fatalf("ID %q: expected URL %q, got %q (found=%v)", want, original, got, ok)
		}
	}
}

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
