// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

//go:build race

package compliance

// The race detector slows execution several-fold, so wall-clock budgets are
// not measured under -race.
const raceEnabled = true
