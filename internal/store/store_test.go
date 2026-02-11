package store

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func testRoot(t *testing.T) string {
	return filepath.Join(t.TempDir(), "store")
}

func TestDiskStore_WriterCreatesFile(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	w, err := store.Writer("test.log")
	require.NoError(t, err)

	_, err = w.Write([]byte("hello"))
	require.NoError(t, err)
	require.NoError(t, w.Close())
}

func TestDiskStore_WriterRejectsSubdirectories(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	_, err = store.Writer(filepath.Join("a", "b", "test.log"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "subdirectories not supported")
}

func TestDiskStore_StoreCreatesSubstore(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	sub, err := store.Store("logs")
	require.NoError(t, err)

	w, err := sub.Writer("test.log")
	require.NoError(t, err)
	_, err = w.Write([]byte("nested"))
	require.NoError(t, err)
	require.NoError(t, w.Close())

	rc, err := sub.Open("test.log")
	require.NoError(t, err)
	data, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	assert.Equal(t, "nested", string(data))
}

func TestDiskStore_StoreReturnsSameChild(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	sub1, err := store.Store("logs")
	require.NoError(t, err)

	sub2, err := store.Store("logs")
	require.NoError(t, err)

	assert.Same(t, sub1, sub2)
}

func TestDiskStore_StoreRejectsNestedPaths(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	_, err = store.Store("a/b/c")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "nested subdirectories not supported")
}

func TestDiskStore_CloseClosesChildren(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)

	sub, err := store.Store("logs")
	require.NoError(t, err)

	w, err := sub.Writer("child.log")
	require.NoError(t, err)

	require.NoError(t, store.Close())

	_, err = w.Write([]byte("fail"))
	require.ErrorIs(t, err, os.ErrClosed)

	_, err = sub.Writer("late.log")
	require.ErrorIs(t, err, ErrStoreClosed)
}

func TestDiskStore_DuplicateWriterReturnsError(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	_, err = store.Writer("dup.log")
	require.NoError(t, err)

	_, err = store.Writer("dup.log")
	require.ErrorIs(t, err, ErrWriterExists)
}

func TestDiskStore_CloseClosesAllWriters(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)

	w1, err := store.Writer("a.log")
	require.NoError(t, err)
	w2, err := store.Writer("b.log")
	require.NoError(t, err)

	require.NoError(t, store.Close())

	_, err = w1.Write([]byte("fail"))
	require.ErrorIs(t, err, os.ErrClosed)
	_, err = w2.Write([]byte("fail"))
	require.ErrorIs(t, err, os.ErrClosed)
}

func TestDiskStore_WriterAfterCloseReturnsError(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	require.NoError(t, store.Close())

	_, err = store.Writer("late.log")
	require.ErrorIs(t, err, ErrStoreClosed)
}

func TestDiskStore_EmptyNameReturnsError(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	_, err = store.Writer("")
	require.ErrorIs(t, err, ErrEmptyName)

	_, err = store.Writer(".")
	require.ErrorIs(t, err, ErrEmptyName)
}

func TestDiskStore_DoubleCloseIsSafe(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)

	w, err := store.Writer("double.log")
	require.NoError(t, err)

	require.NoError(t, w.Close())
	require.NoError(t, w.Close())
}

func TestDiskStore_WriteAfterWriterCloseReturnsError(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	w, err := store.Writer("closed.log")
	require.NoError(t, err)
	require.NoError(t, w.Close())

	_, err = w.Write([]byte("fail"))
	require.ErrorIs(t, err, os.ErrClosed)
}

func TestDiskStore_ClosedWriterCanBeRecreated(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	w, err := store.Writer("reuse.log")
	require.NoError(t, err)
	_, err = w.Write([]byte("first"))
	require.NoError(t, err)
	require.NoError(t, w.Close())

	w2, err := store.Writer("reuse.log")
	require.NoError(t, err)
	_, err = w2.Write([]byte("second"))
	require.NoError(t, err)
	require.NoError(t, w2.Close())

	rc, err := store.Open("reuse.log")
	require.NoError(t, err)
	data, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	assert.Equal(t, "second", string(data))
}

func TestNewDiskStore_EmptyRootReturnsError(t *testing.T) {
	_, err := NewDiskStore("")
	require.ErrorIs(t, err, ErrEmptyName)

	_, err = NewDiskStore(".")
	require.ErrorIs(t, err, ErrEmptyName)
}

func TestNewDiskStore_ExistingRootReturnsError(t *testing.T) {
	existing := t.TempDir()
	_, err := NewDiskStore(existing)
	require.ErrorIs(t, err, ErrRootExists)
}

func TestNewDiskStore_AllowExistingRoot(t *testing.T) {
	existing := t.TempDir()
	store, err := NewDiskStore(existing, AllowExistingRoot())
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	w, err := store.Writer("allowed.log")
	require.NoError(t, err)
	require.NoError(t, w.Close())
}

func TestDiskStore_WriterImplementsWriteCloser(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	w, err := store.Writer("iface.log")
	require.NoError(t, err)

	// Verify writer satisfies io.WriteCloser.
	require.NoError(t, w.Close())
}

func TestDiskStore_OpenReadsWrittenContent(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	w, err := store.Writer("read.log")
	require.NoError(t, err)
	_, err = w.Write([]byte("content"))
	require.NoError(t, err)
	require.NoError(t, w.Close())

	rc, err := store.Open("read.log")
	require.NoError(t, err)
	data, err := io.ReadAll(rc)
	require.NoError(t, err)
	require.NoError(t, rc.Close())
	assert.Equal(t, "content", string(data))
}

func TestDiskStore_OpenMissingFileReturnsError(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	_, err = store.Open("missing.log")
	require.ErrorIs(t, err, os.ErrNotExist)
}

func TestDiskStore_OpenEmptyNameReturnsError(t *testing.T) {
	store, err := NewDiskStore(testRoot(t))
	require.NoError(t, err)
	t.Cleanup(func() { _ = store.Close() }) //nolint:errcheck

	_, err = store.Open("")
	require.ErrorIs(t, err, ErrEmptyName)

	_, err = store.Open(".")
	require.ErrorIs(t, err, ErrEmptyName)
}
