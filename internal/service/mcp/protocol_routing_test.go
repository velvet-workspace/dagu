// Copyright (C) 2026 Yota Hamada
// SPDX-License-Identifier: GPL-3.0-or-later

package mcp

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestHTTPHandlerModernDiscoveryAndToolsListAreStateless(t *testing.T) {
	server := httptest.NewServer(NewHTTPHandler(nil, nil))
	t.Cleanup(server.Close)

	const version = modernMCPProtocolVersion
	discovery := postProtocolRoutingRequest(t, server.URL, version, "", "server/discover", nil)
	require.Equal(t, http.StatusOK, discovery.StatusCode)
	require.Empty(t, discovery.Header.Get("Mcp-Session-Id"))
	discoveryResult := readProtocolRoutingResponse(t, discovery)
	require.Equal(t, "2.0", discoveryResult["jsonrpc"])
	require.Equal(t, "server/discover", discoveryResult["id"])
	result, ok := discoveryResult["result"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "complete", result["resultType"])
	supported, ok := result["supportedVersions"].([]any)
	require.True(t, ok)
	require.Contains(t, supported, version)

	tools := postProtocolRoutingRequest(t, server.URL, version, "", "tools/list", nil)
	require.Equal(t, http.StatusOK, tools.StatusCode)
	require.Empty(t, tools.Header.Get("Mcp-Session-Id"))
	// The current MCP SDK does not echo the session header on every response;
	// successful tools/list with the original session ID proves continuity.
	toolsResult := readProtocolRoutingResponse(t, tools)
	require.Equal(t, "2.0", toolsResult["jsonrpc"])
	require.Equal(t, "tools/list", toolsResult["id"])
	toolsPayload, ok := toolsResult["result"].(map[string]any)
	require.True(t, ok)
	listedTools, ok := toolsPayload["tools"].([]any)
	require.True(t, ok)
	requireRoutingTools(t, listedTools)
}

func TestHTTPHandlerPreservesLegacyStatefulSession(t *testing.T) {
	server := httptest.NewServer(NewHTTPHandler(nil, nil))
	t.Cleanup(server.Close)

	initialize := map[string]any{
		"protocolVersion": "2025-11-25",
		"capabilities":    map[string]any{},
		"clientInfo":      map[string]any{"name": "dagu-legacy-routing-test", "version": "1.0.0"},
	}
	response := postProtocolRoutingRequest(t, server.URL, "", "", "initialize", initialize)
	require.Equal(t, http.StatusOK, response.StatusCode)
	sessionID := response.Header.Get("Mcp-Session-Id")
	require.NotEmpty(t, sessionID)
	initialized := readProtocolRoutingResponse(t, response)
	initializeResult, ok := initialized["result"].(map[string]any)
	require.True(t, ok)
	require.Equal(t, "2025-11-25", initializeResult["protocolVersion"])

	notification := postProtocolRoutingRequest(t, server.URL, "2025-11-25", sessionID, "notifications/initialized", nil)
	require.Equal(t, http.StatusAccepted, notification.StatusCode)

	tools := postProtocolRoutingRequest(t, server.URL, "2025-11-25", sessionID, "tools/list", nil)
	require.Equal(t, http.StatusOK, tools.StatusCode)
	// The current MCP SDK does not echo the session header on every response;
	// successful tools/list with the original session ID proves continuity.
	toolsResult := readProtocolRoutingResponse(t, tools)
	payload, ok := toolsResult["result"].(map[string]any)
	require.True(t, ok)
	listedTools, ok := payload["tools"].([]any)
	require.True(t, ok)
	requireRoutingTools(t, listedTools)
}

func requireRoutingTools(t *testing.T, listedTools []any) {
	t.Helper()
	require.Len(t, listedTools, 4)
	names := make([]string, 0, len(listedTools))
	for _, tool := range listedTools {
		toolObject, ok := tool.(map[string]any)
		require.True(t, ok)
		name, ok := toolObject["name"].(string)
		require.True(t, ok)
		names = append(names, name)
	}
	require.ElementsMatch(t, []string{"dagu_read", "dagu_execute", "dagu_change", "dagu_sync"}, names)
}

type protocolRoutingResponse struct {
	StatusCode int
	Header     http.Header
	body       []byte
}

func postProtocolRoutingRequest(t *testing.T, endpoint, version, sessionID, method string, params map[string]any) protocolRoutingResponse {
	t.Helper()
	if params == nil {
		params = map[string]any{}
	}
	if version == modernMCPProtocolVersion {
		params["_meta"] = map[string]any{
			"io.modelcontextprotocol/protocolVersion":    version,
			"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "dagu-modern-routing-test", "version": "1.0.0"},
			"io.modelcontextprotocol/clientCapabilities": map[string]any{},
		}
	}
	payload := map[string]any{
		"jsonrpc": "2.0",
		"method":  method,
		"params":  params,
	}
	if !strings.HasPrefix(method, "notifications/") {
		payload["id"] = method
	}
	body, err := json.Marshal(payload)
	require.NoError(t, err)

	request, err := http.NewRequest(http.MethodPost, endpoint, bytes.NewReader(body))
	require.NoError(t, err)
	request.Header.Set("Content-Type", "application/json")
	request.Header.Set("Accept", "application/json, text/event-stream")
	request.Header.Set("Mcp-Method", method)
	if version != "" {
		request.Header.Set("Mcp-Protocol-Version", version)
	}
	if sessionID != "" {
		request.Header.Set("Mcp-Session-Id", sessionID)
	}

	response, err := (&http.Client{}).Do(request)
	require.NoError(t, err)
	responseBody, readErr := io.ReadAll(response.Body)
	closeErr := response.Body.Close()
	require.NoError(t, readErr)
	require.NoError(t, closeErr)
	return protocolRoutingResponse{StatusCode: response.StatusCode, Header: response.Header.Clone(), body: responseBody}
}

func readProtocolRoutingResponse(t *testing.T, response protocolRoutingResponse) map[string]any {
	t.Helper()
	body := response.body
	if strings.HasPrefix(response.Header.Get("Content-Type"), "text/event-stream") {
		for line := range strings.SplitSeq(string(body), "\n") {
			if after, ok := strings.CutPrefix(line, "data: "); ok {
				body = []byte(strings.TrimSpace(after))
				break
			}
		}
	}
	var payload map[string]any
	require.NoError(t, json.Unmarshal(body, &payload), string(body))
	return payload
}

type protocolBodyCloseError struct{ io.Reader }

func (protocolBodyCloseError) Close() error { return errors.New("simulated close error") }

func TestHTTPHandlerRoutesValidBodyDespiteCloseError(t *testing.T) {
	const payload = `{"jsonrpc":"2.0","method":"tools/list","id":1}`
	request := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(payload))
	request.Header.Set("Mcp-Protocol-Version", modernMCPProtocolVersion)
	request.Body = protocolBodyCloseError{strings.NewReader(payload)}
	stateful := http.HandlerFunc(func(_ http.ResponseWriter, _ *http.Request) {
		t.Error("unexpected stateful route")
	})
	stateless := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		require.NoError(t, err)
		require.Equal(t, payload, string(body))
		w.WriteHeader(http.StatusOK)
	})
	recorder := httptest.NewRecorder()
	routeStreamableMCPHandlers(stateful, stateless).ServeHTTP(recorder, request)
	require.Equal(t, http.StatusOK, recorder.Code)
}
