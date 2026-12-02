package storage

import "sync"

const base62Alphabet = "0123456789abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ"

type URL struct {
	ID          string
	OriginalURL string
}

type Memory struct {
	mu     sync.RWMutex
	nextID uint64
	urls   map[string]string
	users  map[string][]URL
}

func NewMemory() *Memory {
	return &Memory{
		nextID: 100,
		urls:   make(map[string]string),
		users:  make(map[string][]URL),
	}
}

func (m *Memory) Save(userID, originalURL string) URL {
	m.mu.Lock()
	defer m.mu.Unlock()

	var id string
	for {
		id = encodeBase62(m.nextID)
		m.nextID++
		if _, exists := m.urls[id]; !exists {
			break
		}
	}

	link := URL{ID: id, OriginalURL: originalURL}
	m.urls[id] = originalURL
	m.users[userID] = append(m.users[userID], link)
	return link
}

func (m *Memory) Get(id string) (string, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()

	originalURL, ok := m.urls[id]
	return originalURL, ok
}

func (m *Memory) List(userID string) []URL {
	m.mu.RLock()
	defer m.mu.RUnlock()

	// Copy the slice so callers cannot change the stored user history.
	return append([]URL(nil), m.users[userID]...)
}

func encodeBase62(value uint64) string {
	// Any uint64 fits in at most 11 base62 digits.
	var digits [11]byte
	position := len(digits)

	for {
		position--
		digits[position] = base62Alphabet[value%62]
		value /= 62

		if value == 0 {
			break
		}
	}

	return string(digits[position:])
}
