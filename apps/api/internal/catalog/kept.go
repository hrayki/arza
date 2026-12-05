package catalog

import (
	"sync"
	"time"
)

const (
	keptFor  = time.Hour
	keptMost = 2000
)

type kept[V any] struct {
	mu    sync.Mutex
	items map[string]keptItem[V]
}

type keptItem[V any] struct {
	value V
	at    time.Time
}

func (k *kept[V]) get(key string) (V, bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	it, ok := k.items[key]
	if !ok || time.Since(it.at) > keptFor {
		var zero V
		return zero, false
	}
	return it.value, true
}

func (k *kept[V]) put(key string, value V) {
	k.mu.Lock()
	defer k.mu.Unlock()
	now := time.Now()
	if k.items == nil {
		k.items = map[string]keptItem[V]{}
	}
	if len(k.items) >= keptMost {
		for key, it := range k.items {
			if now.Sub(it.at) > keptFor {
				delete(k.items, key)
			}
		}
		if len(k.items) >= keptMost {
			clear(k.items)
		}
	}
	k.items[key] = keptItem[V]{value, now}
}
