// Copyright (C) 2026 Yota Hamada
// SPDX-License-Identifier: GPL-3.0-or-later

package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	mcpsdk "github.com/modelcontextprotocol/go-sdk/mcp"
	"github.com/stretchr/testify/require"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestSessionlessListenHeartbeatRepeats(t *testing.T) {
	httpServer := httptest.NewServer(newHTTPHandler(NewServer(nil), 10*time.Millisecond))
	t.Cleanup(httpServer.Close)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	body, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0", "id": 1, "method": "subscriptions/listen",
		"params": map[string]any{
			"notifications": map[string]any{"resourceSubscriptions": []string{"dagu://reference/tools"}},
			"_meta": map[string]any{
				mcpsdk.MetaKeyProtocolVersion:    sessionlessRevision,
				mcpsdk.MetaKeyClientInfo:         map[string]any{"name": "dagu-heartbeat-test", "version": "1.0.0"},
				mcpsdk.MetaKeyClientCapabilities: map[string]any{},
			},
		},
	})
	require.NoError(t, err)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, httpServer.URL, bytes.NewReader(body))
	require.NoError(t, err)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("Mcp-Protocol-Version", sessionlessRevision)
	req.Header.Set("Mcp-Method", "subscriptions/listen")
	resp, err := http.DefaultClient.Do(req)
	require.NoError(t, err)
	defer resp.Body.Close()
	require.Equal(t, http.StatusOK, resp.StatusCode)
	require.Empty(t, resp.Header.Get("Mcp-Session-Id"))
	stream := bufio.NewReader(resp.Body)
	for heartbeats := 0; heartbeats < 3; {
		line, err := stream.ReadString('\n')
		require.NoError(t, err)
		if line == ": heartbeat\n" {
			heartbeats++
		}
	}
}
