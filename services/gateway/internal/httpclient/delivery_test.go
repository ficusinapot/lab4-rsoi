package httpclient

import (
	"context"
	"errors"
	"net"
	"net/http"
	"testing"

	"lab2/gateway/internal/models/entities"
)

type failingTransport struct{ err error }

func (f failingTransport) RoundTrip(*http.Request) (*http.Response, error) {
	return nil, f.err
}

func TestClassifyUnsentRequest(t *testing.T) {
	t.Parallel()
	for _, op := range []string{"dial", "read"} {
		t.Run(op, func(t *testing.T) {
			t.Parallel()
			cause := &net.OpError{Op: op, Net: "tcp", Err: context.DeadlineExceeded}
			client := Client{
				http:  &http.Client{Transport: failingTransport{err: cause}},
				slots: make(chan struct{}, 1),
			}
			req, err := http.NewRequestWithContext(t.Context(), http.MethodDelete, "http://example.test", nil)
			if err != nil {
				t.Fatal(err)
			}
			response, err := client.Do(req)
			if response != nil {
				if closeErr := response.Body.Close(); closeErr != nil {
					t.Error(closeErr)
				}
				t.Fatal("expected a transport error")
			}
			if !errors.Is(err, entities.ErrUpstreamTimeout) || !errors.Is(err, cause) {
				t.Fatalf("lost original timeout: %v", err)
			}
			if got := errors.Is(err, entities.ErrUpstreamNotSent); got != (op == "dial") {
				t.Fatalf("request marked as unsent = %t for %s", got, op)
			}
		})
	}
}
