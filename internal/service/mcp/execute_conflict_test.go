// Copyright (C) 2026 Yota Hamada
// SPDX-License-Identifier: GPL-3.0-or-later

package mcp

import (
	"net/http"
	"strings"
	"testing"

	frontendapi "github.com/dagucloud/dagu/v2/internal/service/frontend/api/v1"
)

func TestLaunchConflictRequiresExactRunReadback(t *testing.T) {
	for _, tc := range []struct {
		name   string
		action string
		runID  string
		status int
		want   bool
	}{
		{"start", executeActionStart, "existing-run", http.StatusConflict, true},
		{"enqueue", executeActionEnqueue, "existing-run", http.StatusConflict, true},
		{"no explicit ID", executeActionStart, "", http.StatusConflict, false},
		{"retry", executeActionRetry, "existing-run", http.StatusConflict, false},
		{"stop", executeActionStop, "existing-run", http.StatusConflict, false},
		{"forbidden", executeActionEnqueue, "existing-run", http.StatusForbidden, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			input := executeInput{Action: tc.action, TargetType: executeTargetTypeDAG, Name: "example", DAGRunID: tc.runID}
			out := classifyExecuteToolError(input, &frontendapi.Error{HTTPStatus: tc.status, Message: "original error"})
			result := executeErrorResult(out)
			if !result.IsError {
				t.Fatal("a conflict or authorization error must remain an error")
			}
			if !tc.want {
				if out.Details != nil || out.Message != "original error" {
					t.Fatalf("unrelated error changed: %+v", out)
				}
				return
			}
			if out.Code != executeErrorConflict || out.Details["reconciliationRequired"] != true ||
				out.Details["runUri"] != runURI(input.Name, tc.runID) ||
				out.Details["logsUri"] != runLogsURI(input.Name, tc.runID) ||
				!strings.Contains(out.Message, "Do not replay") ||
				!strings.Contains(out.Message, "outcome remains unresolved") ||
				!strings.HasPrefix(out.Message, "original error") {
				t.Fatalf("missing exact-run reconciliation guidance: %+v", out)
			}
		})
	}
}
