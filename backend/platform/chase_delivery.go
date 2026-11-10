package platform

// Chase delivery and repeat chasers (records-product-gaps).
//
// A chase with an email address goes to the alerts outbox as an email. It is
// sent only when the email adapter is configured: every RECORDS_SMTP_* key
// set and RECORDS_NOTIFY_LIVE=1 (alerts_notifier.go). Otherwise it stays
// "queued in outbox — not sent", which is the case in every environment of
// this build. A chase without an address is "copy only".
//
// A chase can repeat every N days until the items arrive. The repeat job
// runs in-process when RECORDS_CHASE_INTERVAL is a duration of at least one
// minute (e.g. "1h") and RECORDS_AUTO_CHASE is not "off". It adds an
// automatic chase to the series (outbox and history), stops when nothing is
// outstanding or after RECORDS_CHASE_MAX_REPEATS repeats (default 5), and
// escalates from repeat RECORDS_CHASE_ESCALATE_AFTER on (default 2): the
// message says so and the org administrators get an in-app notice.
// POST /chases/run runs it once for the caller's org.

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	chaseQueued = "queued_in_outbox"
	chaseSent   = "sent"
	chaseFailed = "failed"
	chaseCopy   = "copy_only"

	chaseQueuedLabel = "Queued in outbox — not sent (email is not configured)"
	chaseSentLabel   = "Sent by email"
	chaseCopyLabel   = "Not queued: no email address. Copy or download the message"
)

type chaseConfig struct {
	Interval      time.Duration
	Enabled       bool
	MaxRepeats    int
	EscalateAfter int
}

func chaseConfigFromEnv(getenv func(string) string) chaseConfig {
	c := chaseConfig{MaxRepeats: 5, EscalateAfter: 2}
	if d, err := time.ParseDuration(strings.TrimSpace(getenv("RECORDS_CHASE_INTERVAL"))); err == nil && d >= time.Minute {
		c.Interval = d
	}
	c.Enabled = c.Interval > 0 && !strings.EqualFold(strings.TrimSpace(getenv("RECORDS_AUTO_CHASE")), "off")
	if n, err := strconv.Atoi(getenv("RECORDS_CHASE_MAX_REPEATS")); err == nil && n >= 1 && n <= 20 {
		c.MaxRepeats = n
	}
	if n, err := strconv.Atoi(getenv("RECORDS_CHASE_ESCALATE_AFTER")); err == nil && n >= 1 && n <= 20 {
		c.EscalateAfter = n
	}
	return c
}

// deliverChase queues the chase in the outbox and sends it when the email
// adapter is configured. It sets the chase's delivery fields.
func (s *Server) deliverChase(c *Chase) {
	if c.ToEmail == "" {
		c.Delivery, c.DeliveryLabel = chaseCopy, chaseCopyLabel
		return
	}
	st, err := s.alertsStore()
	if err != nil {
		c.Delivery, c.DeliveryLabel, c.DeliveryError = chaseFailed, "Not queued: storage error", "outbox unavailable"
		return
	}
	m := OutboxMessage{ID: newID("obx_"), OrgID: c.OrgID, Channel: "email", MessageType: "chase", Template: "chase", Language: "en",
		ToName: c.ToName, ToMasked: alertsMaskEmail(c.ToEmail), Subject: c.Subject, Body: c.Body,
		Meta:   map[string]string{"chase_id": c.ID, "bundle_id": c.BundleID},
		Status: outboxNotSent, StatusLabel: outboxNotSentLabel, ItemID: c.BundleID, Stage: c.Stage, CreatedAt: c.CreatedAt}
	if err := st.mutate(func(x *alertsState) error {
		x.Outbox[m.ID] = m
		alertsPrune(x, c.OrgID, c.CreatedAt)
		return nil
	}); err != nil {
		c.Delivery, c.DeliveryLabel, c.DeliveryError = chaseFailed, "Not queued: storage error", "outbox unavailable"
		return
	}
	c.OutboxID, c.Delivery, c.DeliveryLabel = m.ID, chaseQueued, chaseQueuedLabel
	n := s.alertsNotifiers()["email"]
	if n == nil || !n.Configured() {
		return
	}
	id, err := n.Send(context.Background(), m, c.ToEmail)
	status, label, msg := "sent", "sent", ""
	if err != nil {
		status, label, msg = "failed", "failed", truncate(err.Error(), 200)
		c.Delivery, c.DeliveryLabel, c.DeliveryError = chaseFailed, "Sending failed; the message is in the outbox", msg
	} else {
		c.Delivery, c.DeliveryLabel = chaseSent, chaseSentLabel
	}
	_ = st.mutate(func(x *alertsState) error {
		v := x.Outbox[m.ID]
		v.Status, v.StatusLabel, v.ProviderID, v.Error = status, label, id, msg
		x.Outbox[m.ID] = v
		return nil
	})
}

// chaseDeliveryNote is the one-line summary for the panel.
func chaseDeliveryNote(c Chase) string {
	switch c.Delivery {
	case chaseSent:
		return "Sent by email to " + alertsMaskEmail(c.ToEmail) + "."
	case chaseQueued:
		return "Queued in the outbox, not sent: email is not configured in this environment. Copy or download the message and send it yourself."
	case chaseFailed:
		return "Sending failed (" + c.DeliveryError + "). Copy or download the message and send it yourself."
	}
	return chaseNothingSent
}

// ---------- repeat job ----------

func repeatChasesSwitchedOff(getenv func(string) string) bool {
	return strings.EqualFold(strings.TrimSpace(getenv("RECORDS_AUTO_CHASE")), "off")
}

func (s *Server) startChaseScheduler() {
	cfg := chaseConfigFromEnv(os.Getenv)
	if !cfg.Enabled {
		return
	}
	quit := make(chan struct{})
	s.chaseQuit = quit
	s.chaseWG.Add(1)
	go func() {
		defer s.chaseWG.Done()
		t := time.NewTicker(cfg.Interval)
		defer t.Stop()
		for {
			select {
			case <-quit:
				return
			case <-t.C:
				orgs, err := s.repo.ListOrgs()
				if err != nil {
					continue
				}
				for _, o := range orgs {
					if o.Kind == "platform" || o.Kind == "karma" {
						continue
					}
					if n, _ := s.runRepeatChases(o.ID, cfg); n > 0 {
						s.auditSystem(o.ID, "chase.repeat", "", fmt.Sprintf("%d automatic chase(s) queued", n))
					}
				}
			}
		}
	}()
}

func (s *Server) stopChaseScheduler() {
	s.chaseStop.Do(func() {
		if s.chaseQuit != nil {
			close(s.chaseQuit)
			s.chaseWG.Wait()
		}
	})
}

type repeatOutcome struct {
	SeriesID string `json:"series_id"`
	BundleID string `json:"bundle_id"`
	Action   string `json:"action"` // chased | escalated | stopped | waiting
	ChaseID  string `json:"chase_id,omitempty"`
	Reason   string `json:"reason,omitempty"`
}

// runRepeatChases adds the due automatic chases of one org. It returns how
// many it queued.
func (s *Server) runRepeatChases(orgID string, cfg chaseConfig) (int, []repeatOutcome) {
	all, err := s.repo.ListChases(orgID)
	if err != nil {
		return 0, nil
	}
	org, _ := s.repo.Org(orgID)
	now := s.now()
	series := map[string][]Chase{}
	for _, c := range all {
		if c.ParentID != "" {
			series[c.ParentID] = append(series[c.ParentID], c)
		}
	}
	var roots []Chase
	for _, c := range all {
		if c.ParentID == "" && c.RepeatEveryDays > 0 && !c.RepeatStopped {
			roots = append(roots, c)
		}
	}
	sort.Slice(roots, func(i, j int) bool { return roots[i].CreatedAt.Before(roots[j].CreatedAt) })
	sys := &authCtx{User: User{ID: "system", Name: "Records"}, Org: org}
	queued := 0
	var out []repeatOutcome
	stop := func(root Chase, reason string) {
		_, _ = s.repo.UpdateChase(orgID, root.ID, func(c *Chase) error {
			c.RepeatStopped, c.StopReason, c.StoppedAt = true, reason, &now
			return nil
		})
		s.auditSystem(orgID, "chase.repeat_stopped", root.ID, reason)
		out = append(out, repeatOutcome{SeriesID: root.ID, BundleID: root.BundleID, Action: "stopped", Reason: reason})
	}
	for _, root := range roots {
		kids := series[root.ID]
		last := root.CreatedAt
		for _, k := range kids {
			if k.CreatedAt.After(last) {
				last = k.CreatedAt
			}
		}
		if now.Sub(last) < time.Duration(root.RepeatEveryDays)*24*time.Hour {
			out = append(out, repeatOutcome{SeriesID: root.ID, BundleID: root.BundleID, Action: "waiting",
				Reason: "next on " + last.AddDate(0, 0, root.RepeatEveryDays).Format("2006-01-02")})
			continue
		}
		if len(kids) >= cfg.MaxRepeats {
			stop(root, fmt.Sprintf("stopped after %d automatic reminders; chase by hand", len(kids)))
			continue
		}
		b, err := s.repo.Bundle(orgID, root.BundleID)
		if err != nil {
			stop(root, "the run no longer exists")
			continue
		}
		rep, e := s.stillMissing(sys, b)
		if e != nil {
			stop(root, "the run's data no longer exists")
			continue
		}
		var picked []missingItem
		for _, it := range rep.Items {
			if contains(root.ItemKeys, it.Key) && it.Outstanding > 0 {
				picked = append(picked, it)
			}
		}
		if len(picked) == 0 {
			stop(root, "everything chased has arrived")
			continue
		}
		seq := len(kids) + 1
		stage := "repeat"
		if seq >= cfg.EscalateAfter {
			stage = "escalated"
		}
		from := s.memberNames(orgID)[root.CreatedBy]
		if from == "" {
			from = org.Name
		}
		lead := fmt.Sprintf("Reminder %d. We wrote on %s and these are still outstanding.", seq, root.CreatedAt.Format("2 January 2006"))
		if stage == "escalated" {
			lead = fmt.Sprintf("Reminder %d (escalated). We first wrote on %s and these are still outstanding; the registers cannot be completed without them.", seq, root.CreatedAt.Format("2 January 2006"))
		}
		note := lead
		if root.LinkID != "" {
			if l, err := s.repo.RequestLink(orgID, root.LinkID); err == nil && requestLinkStatus(l, now) == "active" {
				note += "\n\nYou can still answer and upload with the link in our first message (it works until " + l.ExpiresAt.Format("2 January 2006") + ")."
			}
		}
		if root.Note != "" {
			note += "\n\n" + root.Note
		}
		subject, text := chaseMessage(rep, picked, root.ToName, root.DueDate, note, from, org.Name)
		subject = "Reminder: " + subject
		c := Chase{ID: newID("chs_"), OrgID: orgID, BundleID: root.BundleID, EntityID: rep.EntityID, LocationIDs: rep.LocationIDs, Periods: rep.Periods,
			ToName: root.ToName, ToEmail: root.ToEmail, DueDate: root.DueDate, Note: lead, Subject: subject, Body: text, CreatedBy: "system",
			CreatedAt: now, ParentID: root.ID, Auto: true, Stage: stage, Sequence: seq}
		for _, it := range picked {
			c.ItemKeys = append(c.ItemKeys, it.Key)
			c.Outstanding += it.Outstanding
			if it.RequestID != "" && (it.RequestStatus == "open" || it.RequestStatus == "answered") && !contains(c.RequestIDs, it.RequestID) {
				c.RequestIDs = append(c.RequestIDs, it.RequestID)
			}
		}
		s.deliverChase(&c)
		if err := s.repo.PutChase(c); err != nil {
			continue
		}
		for _, id := range c.RequestIDs {
			_, _ = s.repo.UpdateInfoRequest(orgID, id, func(rq *InfoRequest) error {
				rq.History = append(rq.History, ApprovalEvent{At: now, By: "system", Action: "chased",
					Note: truncate(fmt.Sprintf("Automatic reminder %d (%s): %s", seq, c.ID, c.DeliveryLabel), 300)})
				return nil
			})
		}
		link := "/records/workspace/runs/" + c.BundleID + "/requests"
		title := fmt.Sprintf("Reminder %d queued for %s", seq, nonEmpty(c.ToName, "the client"))
		body := fmt.Sprintf("%d value(s) still outstanding. %s", c.Outstanding, c.DeliveryLabel)
		notify := []string{root.CreatedBy}
		if stage == "escalated" {
			title = fmt.Sprintf("Escalated: reminder %d to %s", seq, nonEmpty(c.ToName, "the client"))
			users, _ := s.repo.ListUsers(orgID)
			for _, u := range users {
				if roleTable[u.Role].Admin && !contains(notify, u.ID) {
					notify = append(notify, u.ID)
				}
			}
		}
		for _, uid := range notify {
			if uid != "" && uid != "system" {
				s.alertsNotify(orgID, title, body, link, uid)
			}
		}
		s.auditSystem(orgID, "chase."+stage, c.ID, fmt.Sprintf("series %s, reminder %d, %d outstanding, %s", root.ID, seq, c.Outstanding, c.Delivery))
		queued++
		out = append(out, repeatOutcome{SeriesID: root.ID, BundleID: root.BundleID, Action: map[bool]string{true: "escalated", false: "chased"}[stage == "escalated"], ChaseID: c.ID})
	}
	return queued, out
}

// POST /chases/run runs the repeat job once for the caller's org.
func (s *Server) handleRunRepeatChases(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	cfg := chaseConfigFromEnv(os.Getenv)
	// RECORDS_AUTO_CHASE=off is the owner's switch for repeat chasers: it
	// stops the manual run too, not only the scheduler.
	if repeatChasesSwitchedOff(os.Getenv) {
		return errf(http.StatusConflict, "auto_chase_off", "repeat chasers are switched off on this server (RECORDS_AUTO_CHASE=off)")
	}
	n, out := s.runRepeatChases(a.Org.ID, cfg)
	if out == nil {
		out = []repeatOutcome{}
	}
	writeJSON(w, http.StatusOK, map[string]any{"queued": n, "series": out, "scheduler": chaseSchedulerView(cfg), "email": s.emailMode()})
	return nil
}

// GET /chases/scheduler describes the repeat job and the email channel.
func (s *Server) handleChaseScheduler(w http.ResponseWriter, _ *http.Request, _ params, a *authCtx) *apiError {
	writeJSON(w, http.StatusOK, map[string]any{"scheduler": chaseSchedulerView(chaseConfigFromEnv(os.Getenv)), "email": s.emailMode()})
	return nil
}

func chaseSchedulerView(c chaseConfig) map[string]any {
	iv := ""
	if c.Interval > 0 {
		iv = c.Interval.String()
	}
	return map[string]any{"enabled": c.Enabled, "interval": iv, "max_repeats": c.MaxRepeats, "escalate_after": c.EscalateAfter,
		"note": "Repeat chasers run in the server when RECORDS_CHASE_INTERVAL is set (e.g. 1h) and RECORDS_AUTO_CHASE is not off. They stop when everything chased has arrived."}
}

func (s *Server) emailMode() map[string]any {
	n := s.alertsNotifiers()["email"]
	live := n != nil && n.Configured()
	mode, note := "outbox", "Email is not configured: chases are queued in the outbox and not sent."
	if live {
		mode, note = "live", "Email is configured: chases with an address are sent."
	}
	return map[string]any{"mode": mode, "live": live, "note": note}
}

// POST /bundles/{id}/chases/{chaseId}/stop stops a repeating series.
func (s *Server) handleStopChase(w http.ResponseWriter, r *http.Request, p params, a *authCtx) *apiError {
	b, e := s.scopedBundle(a, p["id"])
	if e != nil {
		return e
	}
	now := s.now()
	id := p["chaseId"]
	if x, err := s.repo.Chase(a.Org.ID, id); err == nil && x.ParentID != "" {
		id = x.ParentID // stopping any reminder stops its series
	}
	c, err := s.repo.UpdateChase(a.Org.ID, id, func(c *Chase) error {
		if c.BundleID != b.ID {
			return ErrNotFound
		}
		if c.RepeatEveryDays == 0 || c.RepeatStopped {
			return errAlreadyDecided
		}
		c.RepeatStopped, c.StopReason, c.StoppedAt = true, "stopped by "+a.User.Name, &now
		return nil
	})
	switch err {
	case nil:
	case errAlreadyDecided:
		return errf(http.StatusConflict, "not_repeating", "this chase is not repeating")
	default:
		return repoErr(err)
	}
	writeJSON(w, http.StatusOK, s.chaseView(c, s.memberNames(a.Org.ID)))
	return nil
}
