package imapservertests

import (
	"io"
	"testing"

	"github.com/emersion/go-imap/v2"
	"github.com/emersion/go-imap/v2/imapclient"
)

var (
	_ NewClientServerPair                   = func(*testing.T, imap.ConnState, *imapclient.Options) (*imapclient.Client, io.Closer) { return nil, nil }
	_ func(*testing.T, NewClientServerPair) = Run
)

func TestRun(t *testing.T) {
	origRunGeneratedTests := runGeneratedTests
	t.Cleanup(func() {
		runGeneratedTests = origRunGeneratedTests
	})

	type call struct {
		state   imap.ConnState
		options *imapclient.Options
	}

	options := &imapclient.Options{}
	runGeneratedTests = func(t *testing.T, factory NewClientServerPair) {
		factory(t, imap.ConnStateAuthenticated, nil)
		factory(t, imap.ConnStateSelected, options)
	}

	var first, second []call
	firstFactory := func(
		t *testing.T,
		state imap.ConnState,
		options *imapclient.Options,
	) (*imapclient.Client, io.Closer) {
		first = append(first, call{state: state, options: options})
		return nil, nil
	}
	secondFactory := func(
		t *testing.T,
		state imap.ConnState,
		options *imapclient.Options,
	) (*imapclient.Client, io.Closer) {
		second = append(second, call{state: state, options: options})
		return nil, nil
	}

	Run(t, firstFactory)
	if len(first) != 2 {
		t.Fatalf("first factory calls = %d, want 2", len(first))
	}
	if first[0].state != imap.ConnStateAuthenticated || first[0].options != nil {
		t.Errorf("first call = %+v, want state Authenticated and nil options", first[0])
	}
	if first[1].state != imap.ConnStateSelected || first[1].options != options {
		t.Errorf("second call = %+v, want state Selected and supplied options", first[1])
	}
	if len(second) != 0 {
		t.Errorf("second factory calls after first Run = %d, want 0", len(second))
	}

	Run(t, secondFactory)
	if len(second) != 2 {
		t.Fatalf("second factory calls = %d, want 2", len(second))
	}
	if len(first) != 2 {
		t.Errorf("first factory calls after second Run = %d, want 2", len(first))
	}
}
