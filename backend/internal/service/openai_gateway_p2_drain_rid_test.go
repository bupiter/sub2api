package service

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Wei-Shaw/sub2api/internal/config"
	"github.com/Wei-Shaw/sub2api/internal/pkg/ctxkey"
	"github.com/gin-gonic/gin"
	"github.com/stretchr/testify/require"
)

type blockingDisconnectDrainBody struct {
	chunks    [][]byte
	gates     []<-chan struct{}
	index     int
	release   chan struct{}
	closeOnce sync.Once
	closedCh  chan struct{}
}

func newBlockingDisconnectDrainBody(chunks []string, gates []<-chan struct{}) *blockingDisconnectDrainBody {
	raw := make([][]byte, len(chunks))
	for i, c := range chunks {
		raw[i] = []byte(c)
	}
	return &blockingDisconnectDrainBody{
		chunks:   raw,
		gates:    gates,
		release:  make(chan struct{}),
		closedCh: make(chan struct{}),
	}
}

func (b *blockingDisconnectDrainBody) Read(p []byte) (int, error) {
	if b.index < len(b.chunks) {
		i := b.index
		b.index++
		if i < len(b.gates) && b.gates[i] != nil {
			select {
			case <-b.gates[i]:
			case <-b.release:
				return 0, errors.New("upstream body closed")
			}
		}
		return copy(p, b.chunks[i]), nil
	}
	<-b.release
	return 0, errors.New("upstream body closed")
}

func (b *blockingDisconnectDrainBody) Close() error {
	b.closeOnce.Do(func() {
		close(b.release)
		close(b.closedCh)
	})
	return nil
}

func TestOpenAIP2_ClientDisconnectDrainTimeoutBoundsBlockedUpstream(t *testing.T) {
	first := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n"
	second := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"world\"}\n\n"
	allowSecond := make(chan struct{})
	reader := newBlockingDisconnectDrainBody([]string{first, second}, []<-chan struct{}{nil, allowSecond})
	recorder := newOpenAIResponseFlushRecorder()
	recorder.failAfterWrites = 1

	cfg := config.GatewayConfig{
		StreamKeepaliveInterval:             1,
		StreamDataIntervalTimeout:           60,
		OpenAIDisconnectDrainTimeoutSeconds: 1,
	}
	resultCh, errCh := runOpenAIResponseFlushTestAsync(recorder, reader, cfg)
	t.Cleanup(func() { _ = reader.Close() })

	waitOpenAIResponseFlushCount(t, recorder, 1)
	close(allowSecond)

	select {
	case err := <-errCh:
		require.Error(t, err)
		require.Contains(t, err.Error(), "disconnect drain timeout")
		var failoverErr *UpstreamFailoverError
		require.False(t, errors.As(err, &failoverErr), "disconnect drain timeout must not trigger failover")
		<-resultCh
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for client disconnect drain cap to close upstream stream")
	}

	select {
	case <-reader.closedCh:
	case <-time.After(time.Second):
		t.Fatal("expected upstream response body to be closed after drain timeout")
	}
}

func TestOpenAIP2_ClientDisconnectCollectsUsageWithinDrainCap(t *testing.T) {
	first := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n"
	second := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"world\"}\n\n"
	terminal := "data: {\"type\":\"response.completed\",\"response\":{\"status\":\"completed\",\"output\":[],\"usage\":{\"input_tokens\":11,\"output_tokens\":13}}}\n\n"

	recorder := newOpenAIResponseFlushRecorder()
	recorder.failAfterWrites = 1
	cfg := config.GatewayConfig{
		StreamKeepaliveInterval:             1,
		StreamDataIntervalTimeout:           60,
		OpenAIDisconnectDrainTimeoutSeconds: 5,
	}

	result, err := runOpenAIResponseFlushTest(recorder, io.NopCloser(strings.NewReader(first+second+terminal)), cfg)
	require.NoError(t, err)
	require.NotNil(t, result)
	require.Equal(t, 11, result.usage.InputTokens)
	require.Equal(t, 13, result.usage.OutputTokens)
}

func TestOpenAIP2_PassthroughClientDisconnectDrainTimeoutBoundsBlockedUpstream(t *testing.T) {
	gin.SetMode(gin.TestMode)
	first := "data: {\"type\":\"response.output_text.delta\",\"delta\":\"hello\"}\n\n"
	reader := newBlockingDisconnectDrainBody([]string{first}, nil)

	recorder := httptest.NewRecorder()
	c, _ := gin.CreateTestContext(recorder)
	c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
	writer := &passthroughFlushTestWriter{
		ResponseWriter:  c.Writer,
		recorder:        recorder,
		failAfterWrites: 1,
	}
	c.Writer = writer

	svc := &OpenAIGatewayService{cfg: &config.Config{
		Gateway: config.GatewayConfig{
			MaxLineSize:                         defaultMaxLineSize,
			StreamKeepaliveInterval:             1,
			OpenAIDisconnectDrainTimeoutSeconds: 1,
		},
	}}
	resp := &http.Response{
		StatusCode: http.StatusOK,
		Header:     http.Header{"Content-Type": []string{"text/event-stream"}},
		Body:       reader,
	}
	t.Cleanup(func() { _ = reader.Close() })

	errCh := make(chan error, 1)
	go func() {
		_, err := svc.handleStreamingResponsePassthrough(
			context.Background(),
			resp,
			c,
			&Account{ID: 1, Platform: PlatformOpenAI, Name: "p2-drain-test"},
			time.Now(),
			"gpt-6.2-sol",
			"gpt-6.2-sol",
		)
		errCh <- err
	}()

	select {
	case err := <-errCh:
		require.Error(t, err)
		require.Contains(t, err.Error(), "disconnect drain timeout")
		var failoverErr *UpstreamFailoverError
		require.False(t, errors.As(err, &failoverErr), "passthrough drain timeout must not trigger failover")
	case <-time.After(4 * time.Second):
		t.Fatal("timed out waiting for passthrough disconnect drain cap")
	}

	select {
	case <-reader.closedCh:
	case <-time.After(time.Second):
		t.Fatal("expected passthrough upstream body to be closed after drain timeout")
	}
}

func TestOpenAIP2_PropagateOpenAIUpstreamRequestID(t *testing.T) {
	gin.SetMode(gin.TestMode)

	t.Run("api_key forwards header request id", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Request.Header.Set("X-Request-ID", "nginx-rid-12345")

		req := httptest.NewRequest(http.MethodPost, "https://bridge.example.com/v1/responses", nil)
		acct := &Account{ID: 630, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		propagateOpenAIUpstreamRequestID(c, acct, req)
		require.Equal(t, "nginx-rid-12345", req.Header.Get("X-Request-ID"))
	})

	t.Run("api_key falls back to ctxkey request id", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		r := httptest.NewRequest(http.MethodPost, "/responses", nil)
		r = r.WithContext(context.WithValue(r.Context(), ctxkey.RequestID, "ctx-rid-abcdef"))
		c.Request = r

		req := httptest.NewRequest(http.MethodPost, "https://bridge.example.com/responses", nil)
		acct := &Account{ID: 630, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		propagateOpenAIUpstreamRequestID(c, acct, req)
		require.Equal(t, "ctx-rid-abcdef", req.Header.Get("X-Request-ID"))
	})

	t.Run("oauth account does not inject X-Request-ID", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Request.Header.Set("X-Request-ID", "nginx-rid-oauth")

		req := httptest.NewRequest(http.MethodPost, "https://chatgpt.com/backend-api/codex/responses", nil)
		acct := &Account{ID: 1, Platform: PlatformOpenAI, Type: AccountTypeOAuth}
		propagateOpenAIUpstreamRequestID(c, acct, req)
		require.Empty(t, req.Header.Get("X-Request-ID"))
	})

	t.Run("unsafe header values are rejected", func(t *testing.T) {
		rec := httptest.NewRecorder()
		c, _ := gin.CreateTestContext(rec)
		c.Request = httptest.NewRequest(http.MethodPost, "/v1/responses", nil)
		c.Request.Header.Set("X-Request-ID", "bad value with spaces")

		req := httptest.NewRequest(http.MethodPost, "https://bridge.example.com/v1/responses", nil)
		acct := &Account{ID: 630, Platform: PlatformOpenAI, Type: AccountTypeAPIKey}
		propagateOpenAIUpstreamRequestID(c, acct, req)
		require.Empty(t, req.Header.Get("X-Request-ID"))
	})
}
