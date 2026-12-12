package filter

import "testing"

func TestCacheEviction(t *testing.T) {
	const budget = 2*cacheEntryCost + 2*cacheSpanCost // two entries with one span each
	c := newCache(budget)
	k := func(i byte) (x [32]byte) { x[0] = i; return }
	one := []span{{Start: 0, End: 1, Rule: 0, Action: ActionRedact}}
	c.put(k(1), one)
	c.put(k(2), nil)
	if sp, ok := c.get(k(1)); !ok || len(sp) != 1 { // 1 becomes the most recently used
		t.Fatalf("get(1): %v %v", sp, ok)
	}
	c.put(k(3), one) // over budget: the least recently used entry (2) goes
	if _, ok := c.get(k(2)); ok {
		t.Error("the least recently used entry was not evicted")
	}
	for _, i := range []byte{1, 3} {
		if _, ok := c.get(k(i)); !ok {
			t.Errorf("entry %d evicted", i)
		}
	}
	if c.size != budget || c.lru.Len() != len(c.items) {
		t.Errorf("size %d (want %d), lru %d, items %d", c.size, budget, c.lru.Len(), len(c.items))
	}
	c.put(k(4), make([]span, 100)) // larger than the whole cache: not stored
	if _, ok := c.get(k(4)); ok || c.size != budget {
		t.Errorf("oversize entry stored: size %d", c.size)
	}
	c.put(k(1), nil) // an existing key is not replaced
	if sp, _ := c.get(k(1)); len(sp) != 1 {
		t.Errorf("existing entry replaced: %v", sp)
	}
}
