// Copyright (C) 2026 Yota Hamada
// SPDX-License-Identifier: GPL-3.0-or-later

package mcp

import (
	"strings"
	"testing"
)

func TestRunsQueryRecoveryGuidance(t *testing.T) {
	for _, tc := range []struct {
		name  string
		input readInput
		hint  string
	}{
		{"top-level name", readInput{Target: readTargetRuns, Name: "example"}, "put name in the query string"},
		{"top-level run ID", readInput{Target: readTargetRuns, DAGRunID: "run-1"}, "To read one exact run"},
		{"unsupported pagination", readInput{Target: readTargetRuns, Query: "perPage=20"}, "For pagination use limit and cursor"},
		{"valid filtered list", readInput{Target: readTargetRuns, Query: "name=example&limit=20"}, ""},
		{"valid run ID filter", readInput{Target: readTargetRuns, Query: "dagRunId=run-1&limit=1"}, ""},
		{"valid DAG pagination", readInput{Target: readTargetDAGs, Query: "page=1&perPage=20"}, ""},
		{"other target unchanged", readInput{Target: readTargetDAGs, Query: "unsupported=1"}, "Unsupported query parameter."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			err := validateTargetReadInput(&tc.input)
			if tc.hint == "" {
				if err != nil {
					t.Fatalf("valid input rejected: %+v", err)
				}
				return
			}
			if err == nil || err.Code != readErrorInvalidToolInput || !strings.Contains(err.Message, tc.hint) {
				t.Fatalf("expected actionable invalid-input error %q; got %+v", tc.hint, err)
			}
		})
	}
}
