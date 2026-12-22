go-imap-server-tests
======================

Reusable `imapclient` tests extracted from
`github.com/emersion/go-imap/v2/imapclient`. Run them against any IMAP server
implementation through a factory callback.

Usage
-----

```go
import (
	"io"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	imapservertests "github.com/foxcpp/go-imap-server-tests"
)

func factory(t *testing.T, state imap.ConnState, options *imapclient.Options) (*imapclient.Client, io.Closer) {
	// Start your test server, then dial it with imapclient.New(conn, options)
	// or imapclient.DialInsecure(addr, options). Forward options unchanged.

	// Establish the requested state:
	// - ConnStateNotAuthenticated: connected, not logged in
	// - ConnStateAuthenticated: logged in, INBOX exists with simpleRawMessage appended
	// - ConnStateSelected: same as Authenticated, then INBOX selected

	// Return the client and an io.Closer that stops the server and releases resources.
	return client, serverCloser
}

func TestIMAPServer(t *testing.T) {
	imapservertests.Run(t, factory)
}
```

Factory contract
----------------

```go
type NewClientServerPair func(
	t *testing.T,
	state imap.ConnState,
	options *imapclient.Options,
) (*imapclient.Client, io.Closer)
```

- `Run(t, factory)` passes the supplied factory to every generated test; no
  package-global factory state is stored.
- Each generated test calls `factory` for a fresh pair and defers
  `client.Close()` and the returned closer's `Close()` (where the test closes
  the client explicitly, only the server closer is deferred). The factory owns
  both objects and must return non-nil values.
- `options` is `nil` for ordinary pair construction. Options-aware tests (for
  example unilateral data handlers) pass their `*imapclient.Options`; forward it
  when constructing the client.
- The factory establishes `state`. Tests use the upstream credentials
  (`testUsername` / `testPassword`) and expect INBOX to contain one appended
  `simpleRawMessage`; see `upstream_declarations.go` for exact fixture values.
- Call `t.Fatal` or `t.Skip` from the factory on setup failure or unsupported
  server behavior.

Generated tests and regeneration
--------------------------------

Generated files (`*.go` at the repository root) are committed. Do not edit them
by hand. Refresh them from the repository root with:

```sh
go generate ./...
```

The directive runs `go tool github.com/foxcpp/go-imap-server-tests/cmd/updatetests`
(declared in `go.mod`). Generation selects test files and individual tests whose
AST calls `newClientServerPair` or `newClientServerPairWithOptions`, directly or
through a helper; unsupported constructor patterns fail generation instead of
being skipped silently.

Not extracted:

- `dovecot_test.go`, `example_test.go`, `notify_encode_test.go`, and
  `starttls_test.go` contain no supported pair-constructor call (they use a
  Dovecot process, examples, internal encoders, or raw `newMemClientServerPair`
  connections).
- Tests in otherwise eligible files that never call a supported pair
  constructor (for example `TestWaitGreeting_eof` in `client_test.go`, which
  uses `net.Pipe`) are omitted.

Validation
----------

`go test ./...` runs the generated suite through an `imapmemserver`-backed
factory in `imapservertests_mem_test.go`.
