// Package store implements a sandboxed file store backed by the filesystem.
//
// Each store is rooted at a directory and all file operations are confined to it via [os.Root].
// Writers are tracked so the store can close them all on shutdown. Child stores created with
// [Store.Store] scope a subdirectory; closing a parent closes its children and their writers.
package store
