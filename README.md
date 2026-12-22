go-imap-server-tests
======================

imapclient tests extracted from github.com/go-imap/v2/imapclient source code
that run against imapmemserver, patched to run against a provided server handler.

How-to
--------

```go

provideInstance := func(t *testing.T, state imap.ConnState) (*imapclient.Client, io.Closer) {
  // setup your test server here e.g.
  server := utils.TestServer(t)

  // dial it with imapclient
  cl, err := imapclient.DialInsecure(...)
  if err != nil {
    t.Fatal(err)
  }

  // if state is Authenticated -> login as some user
  // if state is Selected -> login as some user and select some mailbox (possibly INBOX)

  // server implements io.Closer so Run will run cleanup.
  return cl, server 
}

// Each test runs as a subtest with a fresh server+client pair.
imapservertests.Run(t, provideInstance)
```
