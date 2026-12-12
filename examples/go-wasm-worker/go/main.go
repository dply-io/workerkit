//go:build wasip1

// A Go program built as a WASI reactor (GOOS=wasip1 -buildmode=c-shared) for the Worker in ../src.
// The JS side calls the exports below; no TinyGo, no wasm_exec.js.
package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"strings"
	"unsafe"
)

func main() {} // never runs in a reactor

// keep holds buffers handed to JS so the Go GC does not free them.
var keep = map[uintptr][]byte{}

//go:wasmexport alloc
func alloc(n int32) uintptr {
	b := make([]byte, n)
	p := uintptr(unsafe.Pointer(&b[0]))
	keep[p] = b
	return p
}

//go:wasmexport free
func free(p uintptr) { delete(keep, p) }

// handle takes a JSON request {"text": "..."} at (ptr,len) and returns a pointer and length packed as
// ptr<<32|len of a JSON reply the caller reads then frees.
//
//go:wasmexport handle
func handle(ptr, n int32) uint64 {
	in := keep[uintptr(ptr)][:n] // ptr came from alloc
	var req struct{ Text string }
	out := []byte(`{"error":"bad json"}`)
	if json.Unmarshal(in, &req) == nil {
		sum := sha256.Sum256([]byte(req.Text))
		words := map[string]int{}
		for _, w := range strings.Fields(strings.ToLower(req.Text)) {
			words[w]++
		}
		top := make([]string, 0, len(words))
		for w := range words {
			top = append(top, w)
		}
		sort.Slice(top, func(i, j int) bool {
			return words[top[i]] > words[top[j]] || words[top[i]] == words[top[j]] && top[i] < top[j]
		})
		if len(top) > 3 {
			top = top[:3]
		}
		out, _ = json.Marshal(map[string]any{"sha256": hex.EncodeToString(sum[:]), "words": len(strings.Fields(req.Text)), "top": top, "runtime": "go/wasip1"})
	}
	p := alloc(int32(len(out)))
	copy(keep[p], out)
	return uint64(p)<<32 | uint64(len(out))
}
