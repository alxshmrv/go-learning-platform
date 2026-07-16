package main

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"
)

func TestServeHTTPDrainsRequestsBeforeCancellingTheirBaseContext(t *testing.T) {
	rootCtx, stop := context.WithCancel(context.Background())
	requestBaseCtx, cancelRequests := context.WithCancel(context.Background())
	requestStarted := make(chan context.Context, 1)
	releaseRequest := make(chan struct{})

	server := &http.Server{
		Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
			requestStarted <- request.Context()
			select {
			case <-releaseRequest:
				writer.WriteHeader(http.StatusNoContent)
			case <-request.Context().Done():
				t.Errorf("request context cancelled before graceful drain: %v", request.Context().Err())
			}
		}),
		BaseContext: func(net.Listener) context.Context { return requestBaseCtx },
	}
	shutdownStarted := make(chan struct{})
	server.RegisterOnShutdown(func() { close(shutdownStarted) })
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	serveDone := make(chan error, 1)
	go func() {
		serveDone <- serveHTTP(rootCtx, discardLogger(), server, listener, cancelRequests, time.Second)
	}()

	responseDone := make(chan error, 1)
	client := &http.Client{Timeout: time.Second}
	go func() {
		response, requestErr := client.Get("http://" + listener.Addr().String()) //nolint:gosec // local test server
		if requestErr == nil {
			_ = response.Body.Close()
			if response.StatusCode != http.StatusNoContent {
				requestErr = errors.New("unexpected response status")
			}
		}
		responseDone <- requestErr
	}()

	requestCtx := <-requestStarted
	stop()
	<-shutdownStarted
	select {
	case err := <-serveDone:
		t.Fatalf("server stopped before active request drained: %v", err)
	default:
	}
	select {
	case <-requestCtx.Done():
		t.Fatalf("request context cancelled before graceful drain: %v", requestCtx.Err())
	default:
	}

	close(releaseRequest)
	if err := <-responseDone; err != nil {
		t.Fatalf("request failed: %v", err)
	}
	if err := <-serveDone; err != nil {
		t.Fatalf("serveHTTP() error = %v", err)
	}
	select {
	case <-requestCtx.Done():
	case <-time.After(time.Second):
		t.Fatal("request base context was not cancelled after graceful drain")
	}
}

func TestServeHTTPForcesCancellationAfterShutdownDeadline(t *testing.T) {
	rootCtx, stop := context.WithCancel(context.Background())
	requestBaseCtx, cancelRequests := context.WithCancel(context.Background())
	requestStarted := make(chan struct{}, 1)

	server := &http.Server{
		Handler: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			requestStarted <- struct{}{}
			<-requestBaseCtx.Done()
		}),
		BaseContext: func(net.Listener) context.Context { return requestBaseCtx },
	}
	listener, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	serveDone := make(chan error, 1)
	go func() {
		serveDone <- serveHTTP(rootCtx, discardLogger(), server, listener, cancelRequests, 30*time.Millisecond)
	}()
	requestDone := make(chan struct{})
	client := &http.Client{Timeout: time.Second}
	go func() {
		defer close(requestDone)
		response, _ := client.Get("http://" + listener.Addr().String()) //nolint:gosec // local test server
		if response != nil {
			_ = response.Body.Close()
		}
	}()

	<-requestStarted
	stop()
	err = <-serveDone
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("serveHTTP() error = %v, want shutdown deadline", err)
	}
	if !errors.Is(requestBaseCtx.Err(), context.Canceled) {
		t.Fatalf("request base context error = %v", requestBaseCtx.Err())
	}
	select {
	case <-requestDone:
	case <-time.After(time.Second):
		t.Fatal("HTTP client did not observe forced server close")
	}
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}
