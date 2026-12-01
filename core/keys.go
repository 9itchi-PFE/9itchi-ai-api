package core

import (
	"strings"
	"sync"
	"time"
)

// keyRest is how long a key the provider refused (401, 402, 403, 429) is left aside.
const keyRest = time.Hour

// keyRing spreads a provider's calls over its keys: each call starts at the next key (round robin) and a refused
// key rests for keyRest while the others are tried. One ring per provider name.
type keyRing struct {
	mu      sync.Mutex
	next    int
	resting map[string]time.Time
}

var (
	ringsMu sync.Mutex
	rings   = map[string]*keyRing{}
)

func ringOf(provider string) *keyRing {
	ringsMu.Lock()
	defer ringsMu.Unlock()
	r, ok := rings[provider]
	if !ok {
		r = &keyRing{resting: map[string]time.Time{}}
		rings[provider] = r
	}
	return r
}

// splitKeys reads a comma separated list of keys (spaces and empty entries out, duplicates once).
func splitKeys(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, k := range strings.Split(s, ",") {
		if k = strings.TrimSpace(k); k != "" && !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out
}

// pickKeys is the keys an admin set (a comma separated list too) and the env keys, pooled (each once), so every
// key takes its turn.
func pickKeys(admin func() string, env string) []string {
	token := ""
	if admin != nil {
		token = admin()
	}
	return splitKeys(token + "," + env)
}

// order is the keys to try for one call: from the next key round, resting keys last.
func (r *keyRing) order(keys []string, now time.Time) []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	start := r.next % len(keys)
	r.next++
	var ready, rest []string
	for i := range keys {
		k := keys[(start+i)%len(keys)]
		if until, ok := r.resting[k]; ok && now.Before(until) {
			rest = append(rest, k)
		} else {
			ready = append(ready, k)
		}
	}
	return append(ready, rest...)
}

func (r *keyRing) rest(key string, until time.Time) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.resting[key] = until
}

// refusedKey tells an error of a key the provider will not serve now (wrong key, plan, credits or rate), as
// doJSON words it.
func refusedKey(err error) bool {
	if err == nil {
		return false
	}
	switch err.Error() {
	case "status 401", "status 402", "status 403", "status 429":
		return true
	}
	return false
}

// withKeys runs one provider call with its keys: a refused answer rests that key and the next is tried. It returns
// the key of the last try (the one to report the usage with) and its error; no key is ErrNoKey.
func withKeys(provider string, keys []string, call func(key string) error) (string, error) {
	if len(keys) == 0 {
		return "", ErrNoKey
	}
	ring := ringOf(provider)
	order := ring.order(keys, time.Now())
	var err error
	for i, k := range order {
		if err = call(k); !refusedKey(err) || i == len(order)-1 {
			return k, err
		}
		ring.rest(k, time.Now().Add(keyRest))
	}
	return "", err // unreachable: order is never empty
}
