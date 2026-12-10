package host

import "testing"

// A Secrets Store's key must never be a valid worker name, or a worker deployed under that
// name would read the store's values as its own secrets.
func TestStoreKeyIsNeverAWorkerName(t *testing.T) {
	for _, c := range [][2]string{{"1", "default"}, {"42", "prod"}, {"", ""}} {
		if k := storeKey(c[0], c[1]); validName(k) {
			t.Fatalf("storeKey(%q, %q) = %q is a valid worker name", c[0], c[1], k)
		}
	}
}
