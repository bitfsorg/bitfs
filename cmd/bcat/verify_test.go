package main

import (
	"bytes"
	"net/http"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/bitfsorg/bitfs/internal/client"
)

// Without a txid nothing can be verified, so --verify must fail before
// downloading instead of being skipped.
func TestVerifyFlag_NoTxID(t *testing.T) {
	srv := newMockDaemon(t,
		func(w http.ResponseWriter, _ *http.Request) {
			serveJSON(w, client.MetaResponse{
				PNode: testPubKey, Type: "file", Path: "/a.txt",
				KeyHash: testKeyHash("aa"), Access: "free",
			})
		},
		func(http.ResponseWriter, *http.Request) { t.Error("content must not be fetched") },
	)
	defer srv.Close()

	var stdout, stderr bytes.Buffer
	code := run([]string{"--verify", "--host", srv.URL, makeURI("/a.txt")}, &stdout, &stderr)
	assert.Equal(t, 4, code)
	assert.Contains(t, stderr.String(), "cannot verify")
	assert.Empty(t, stdout.String())
}
