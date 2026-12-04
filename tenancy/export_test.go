package tenancy

// CachedHosts reports how many hosts h's cache holds, for the bound tests.
func (h *Hosts) CachedHosts() int {
	h.mu.Lock()
	defer h.mu.Unlock()

	return len(h.entries)
}
