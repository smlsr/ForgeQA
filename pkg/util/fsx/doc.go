// Package fsx holds the file-system helpers that must be safe by default:
// resolving real paths, deciding whether a path really lives inside an
// allowlist, copying trees, hashing files and writing files atomically.
//
// WithinAny is the guard for every place that turns a user- or model-supplied
// path into file access (workspace reads, artifact export, tool sandboxes).
// It compares real paths, with every symlink resolved, so a link inside an
// allowed folder that points outside it is rejected. It fails closed: any
// error while resolving counts as "not within".
package fsx
