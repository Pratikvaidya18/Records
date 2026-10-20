// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import "time"

// statutoryNow is the current time in India Standard Time. Return due dates,
// overdue status and default wage periods are Indian calendar dates: taken
// from UTC, "today" lagged by a day between 00:00 and 05:30 IST, so the
// returns calendar called an item due that the alerts (which already use
// IST) called overdue.
func (s *Server) statutoryNow() time.Time { return s.now().In(alertsIST) }
