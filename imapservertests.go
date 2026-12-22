// Package imapservertests provides reusable upstream imapclient tests that run
// against a server implementation supplied by a callback.
package imapservertests

//go:generate go tool github.com/foxcpp/go-imap-server-tests/cmd/updatetests

import (
	"io"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

// NewClientServerPair creates a test server and a client connected to it in
// state. options is nil for ordinary construction. The returned closer releases
// the pair's resources when the test completes.
type NewClientServerPair func(
	t *testing.T,
	state imap.ConnState,
	options *imapclient.Options,
) (*imapclient.Client, io.Closer)

// runGeneratedTests dispatches the generated test suite. It defaults to the
// generated aggregate runner and is replaceable in package tests.
var runGeneratedTests = runTests

// Run executes all extracted tests using factory to construct a fresh
// client/server pair for each test. Each call uses its own factory.
func Run(t *testing.T, factory NewClientServerPair) {
	runGeneratedTests(t, factory)
}
