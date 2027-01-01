package main

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/bitfsorg/bitfs/internal/client"
	"github.com/bitfsorg/bitfs/internal/daemon"
	"github.com/bitfsorg/libbitfs-go/vault"
)

// TestDaemonServesDuplicatesAndVaultsSeparately runs the production adapters
// behind a real daemon: two vaults hold the same paths with identical content,
// and every file must be readable by a remote client.
func TestDaemonServesDuplicatesAndVaultsSeparately(t *testing.T) {
	v := openTestVault(t, initTestWallet(t))
	defer v.Close()
	addTestFeeUTXO(t, v, 10_000_000)
	require.NoError(t, v.State.Save())
	_, err := v.Wallet.CreateVault(v.WState, "second")
	require.NoError(t, err)

	local := filepath.Join(t.TempDir(), "f.txt")
	require.NoError(t, os.WriteFile(local, []byte("identical"), 0600))
	for idx := uint32(0); idx < 2; idx++ {
		for _, p := range []string{"/a.txt", "/b.txt"} {
			_, err := v.PutFile(&vault.PutOpts{VaultIndex: idx, LocalFile: local, RemotePath: p, Access: "free"})
			require.NoError(t, err)
		}
	}

	d, err := daemon.New(daemon.DefaultConfig(), newVaultWalletAdapter(v), newVaultStoreAdapter(v), newVaultMetanetAdapter(v))
	require.NoError(t, err)
	srv := httptest.NewServer(d.Handler())
	defer srv.Close()
	c := client.New(srv.URL)

	seen := map[string]bool{}
	for idx := uint32(0); idx < 2; idx++ {
		for _, p := range []string{"/a.txt", "/b.txt"} {
			node := v.State.FindNodeInVault(idx, p)
			require.NotNil(t, node)
			meta, err := c.GetMeta(node.PubKeyHex, p)
			require.NoError(t, err, "vault %d %s", idx, p)
			require.Equal(t, node.PubKeyHex, meta.PNode)

			rc, err := c.GetNodeData(meta.PNode, meta.KeyHash)
			require.NoError(t, err)
			data, err := io.ReadAll(rc)
			require.NoError(t, err)
			_ = rc.Close()
			want, err := v.NodeContent(hexToBytes(node.PubKeyHex), hexToBytes(node.KeyHash))
			require.NoError(t, err)
			require.Equal(t, want, data)
			seen[string(data)] = true
		}
	}
	assert.Len(t, seen, 4, "each node has its own ciphertext")

	// Removed content is no longer served, with or without pnode.
	node := v.State.FindNodeInVault(0, "/a.txt")
	_, err = v.Remove(&vault.RemoveOpts{Path: "/a.txt"})
	require.NoError(t, err)
	_, err = c.GetNodeData(node.PubKeyHex, node.KeyHash)
	require.ErrorIs(t, err, client.ErrNotFound)
	_, err = c.GetNodeData("zz", node.KeyHash)
	require.Error(t, err)
}
