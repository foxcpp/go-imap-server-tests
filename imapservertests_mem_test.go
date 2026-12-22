package imapservertests

import (
	"io"
	"log"
	"net"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
	"github.com/emersion/go-imap/v2/imapserver"
	"github.com/emersion/go-imap/v2/imapserver/imapmemserver"
)

func TestRunAgainstImapMemServer(t *testing.T) {
	var calls atomic.Int32
	factory := func(t *testing.T, state imap.ConnState, options *imapclient.Options) (*imapclient.Client, io.Closer) {
		t.Helper()
		calls.Add(1)
		return newImapMemServerPair(t, state, options)
	}

	Run(t, factory)

	if calls.Load() == 0 {
		t.Fatal("Run did not invoke the factory")
	}
}

func newImapMemServerPair(t *testing.T, state imap.ConnState, options *imapclient.Options) (*imapclient.Client, io.Closer) {
	t.Helper()

	memServer := imapmemserver.New()
	user := imapmemserver.NewUser(testUsername, testPassword)
	if err := user.Create("INBOX", nil); err != nil {
		t.Fatalf("Create INBOX: %v", err)
	}
	memServer.AddUser(user)

	server := imapserver.New(&imapserver.Options{
		NewSession: func(*imapserver.Conn) (imapserver.Session, *imapserver.GreetingData, error) {
			return memServer.NewSession(), nil, nil
		},
		InsecureAuth: true,
		Logger:       log.New(io.Discard, "", 0),
		Caps: imap.CapSet{
			imap.CapIMAP4rev1: {},
			imap.CapIMAP4rev2: {},
		},
	})

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("net.Listen: %v", err)
	}

	closer := &imapMemServerCloser{
		server: server,
		done:   make(chan error, 1),
	}
	go func() {
		closer.done <- server.Serve(ln)
	}()

	client, err := imapclient.DialInsecure(ln.Addr().String(), options)
	if err != nil {
		closer.Close()
		t.Fatalf("DialInsecure: %v", err)
	}

	fail := func(format string, args ...any) {
		_ = client.Close()
		_ = closer.Close()
		t.Fatalf(format, args...)
	}

	if state >= imap.ConnStateAuthenticated {
		if err := client.Login(testUsername, testPassword).Wait(); err != nil {
			fail("Login().Wait() = %v", err)
		}

		appendCmd := client.Append("INBOX", int64(len(simpleRawMessage)), nil)
		_, _ = appendCmd.Write([]byte(simpleRawMessage))
		if err := appendCmd.Close(); err != nil {
			fail("AppendCommand.Close() = %v", err)
		}
		if _, err := appendCmd.Wait(); err != nil {
			fail("AppendCommand.Wait() = %v", err)
		}
	}
	if state >= imap.ConnStateSelected {
		if _, err := client.Select("INBOX", nil).Wait(); err != nil {
			fail("Select().Wait() = %v", err)
		}
	}

	return client, closer
}

type imapMemServerCloser struct {
	server *imapserver.Server
	done   chan error
	once   sync.Once
	err    error
}

func (c *imapMemServerCloser) Close() error {
	c.once.Do(func() {
		closeErr := c.server.Close()
		serveErr := <-c.done
		if closeErr != nil {
			c.err = closeErr
		} else {
			c.err = serveErr
		}
	})
	return c.err
}
