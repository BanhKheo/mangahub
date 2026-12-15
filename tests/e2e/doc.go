// Package e2e holds the end-to-end tests. They start the whole system in the
// test process: the Catalog Service (gRPC) and the backend (HTTP API with
// WebSocket chat, TCP sync and UDP notifications), each on its own localhost
// port, and drive it through every protocol.
package e2e
