// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Document Review webhooks: after every review pass (and an auditor's
// decision) the calling module's callback_url receives the status and the
// remarks, signed with the service account's webhook secret:
//
//	X-Records-Event:    docreview.round_completed | docreview.escalated | docreview.completed
//	X-Records-Delivery: delivery id (idempotency key for the receiver)
//	X-Svc-Signature:    t=<unix seconds>,v1=<hex HMAC-SHA256(secret, "<t>.<body>")>
//
// The signature is the service framework's (svc.SignWebhook), so callers
// check it with svc.VerifyWebhook as they do for job callbacks.
//
// Targets must be https and must not resolve to a private, loopback or
// link-local address (checked when connecting, so DNS cannot be used to
// reach the internal network). RECORDS_SVC_ALLOW_INSECURE_CALLBACKS=1 (the
// framework's switch) lifts both rules for development and tests only. Records' own
// modules use "internal:<module>" targets delivered in process.

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"syscall"
	"time"

	"interim-registers/docreview"
	"interim-registers/svc"
)

var drWebhookBackoff = []time.Duration{0, 2 * time.Second, 10 * time.Second, 30 * time.Second}

func drAllowPrivate() bool { return os.Getenv("RECORDS_SVC_ALLOW_INSECURE_CALLBACKS") == "1" }

// drCheckCallback validates a callback target when a submission is opened.
func drCheckCallback(raw string) error {
	if raw == "" {
		return nil
	}
	if strings.HasPrefix(raw, "internal:") {
		return errors.New("internal: targets are reserved for Records' own modules")
	}
	u, err := url.Parse(raw)
	if err != nil || u.Host == "" || len(raw) > 500 || u.User != nil {
		return errors.New("callback_url must be an absolute https URL without credentials")
	}
	if u.Scheme != "https" && !(u.Scheme == "http" && drAllowPrivate()) {
		return errors.New("callback_url must use https")
	}
	return nil
}

func drBlockedIP(ip net.IP) bool {
	return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip.IsUnspecified() || ip.IsMulticast() ||
		ip.Equal(net.ParseIP("169.254.169.254"))
}

var drWebhookClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		Proxy: nil,
		DialContext: (&net.Dialer{Timeout: 5 * time.Second, Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			if ip := net.ParseIP(host); ip == nil || (drBlockedIP(ip) && !drAllowPrivate()) {
				return fmt.Errorf("webhook target %s is not a public address", host)
			}
			return nil
		}}).DialContext,
		MaxIdleConns: 4, IdleConnTimeout: 30 * time.Second, TLSHandshakeTimeout: 5 * time.Second,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

// drSignature is the X-Svc-Signature value of body; secret is the
// account's webhook secret as configured (base64), decoded as the
// framework does for job callbacks.
func drSignature(secret string, ts int64, body []byte) string {
	key, _ := base64.StdEncoding.DecodeString(secret)
	t := strconv.FormatInt(ts, 10)
	return "t=" + t + ",v1=" + svc.SignWebhook(key, t, body)
}

// drPayload is the webhook body and the GET status body's core.
func drPayload(sub DRSubmission, event, deliveryID string, at time.Time) []byte {
	b, _ := json.Marshal(map[string]any{"id": deliveryID, "event": event, "occurred_at": at, "submission_id": sub.ID, "external_ref": sub.ExternalRef,
		"module": sub.Module, "status": sub.Status, "remarks": docreview.Remarks(sub.Status)})
	return b
}

// RegisterDocReviewModule installs the in-process callback of one of
// Records' own modules ("internal:<module>").
func (s *Server) RegisterDocReviewModule(module string, fn func(orgID string, payload []byte)) {
	s.dr.mu.Lock()
	defer s.dr.mu.Unlock()
	if s.dr.internal == nil {
		s.dr.internal = map[string]func(string, []byte){}
	}
	s.dr.internal[module] = fn
}

func (s *Server) drQueueWebhook(sub DRSubmission, event string) {
	if sub.CallbackURL == "" {
		return
	}
	st, err := s.drStore()
	if err != nil {
		return
	}
	now := s.now()
	d := DRDelivery{ID: newID("drw_"), OrgID: sub.OrgID, SubmissionID: sub.ID, Event: event, Target: sub.CallbackURL, Status: "pending", CreatedAt: now, UpdatedAt: now}
	secret := sub.CallbackSecret
	body := drPayload(sub, event, d.ID, now)
	if err := st.mutate(func(x *drState) error { x.Deliveries[d.ID] = d; return nil }); err != nil {
		return
	}
	s.drGo(func() { s.drDeliver(d, secret, body) })
}

func (s *Server) drDeliver(d DRDelivery, secret string, body []byte) {
	st, _ := s.drStore()
	record := func(status string, code int, msg string) {
		_ = st.mutate(func(x *drState) error {
			cur := x.Deliveries[d.ID]
			cur.Attempts++
			cur.Status, cur.LastStatus, cur.LastError, cur.UpdatedAt = status, code, truncate(msg, 300), s.now()
			x.Deliveries[d.ID] = cur
			return nil
		})
	}
	if mod, ok := strings.CutPrefix(d.Target, "internal:"); ok {
		s.dr.mu.Lock()
		fn := s.dr.internal[mod]
		s.dr.mu.Unlock()
		if fn == nil {
			record("failed", 0, "no in-process module "+mod)
			return
		}
		fn(d.OrgID, body)
		record("delivered", 200, "")
		return
	}
	for i, wait := range drWebhookBackoff {
		if wait > 0 {
			s.dr.mu.Lock()
			stopped := s.dr.stopped
			s.dr.mu.Unlock()
			if stopped {
				record("failed", 0, "server stopped before the retry")
				return
			}
			time.Sleep(wait)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, d.Target, bytes.NewReader(body))
		if err != nil {
			cancel()
			record("failed", 0, "invalid target")
			return
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "Records-DocReview/1")
		req.Header.Set("X-Records-Event", d.Event)
		req.Header.Set("X-Records-Delivery", d.ID)
		req.Header.Set(svc.HeaderSignature, drSignature(secret, s.now().Unix(), body))
		res, err := drWebhookClient.Do(req)
		code, msg := 0, ""
		if err != nil {
			msg = err.Error()
		} else {
			_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 64<<10))
			res.Body.Close()
			code = res.StatusCode
			if code >= 200 && code < 300 {
				cancel()
				record("delivered", code, "")
				return
			}
			msg = "HTTP " + strconv.Itoa(code)
		}
		cancel()
		status := "pending"
		if i == len(drWebhookBackoff)-1 {
			status = "failed"
			log.Printf("platform: docreview webhook %s to %s failed: %s", d.ID, d.Target, msg)
		}
		record(status, code, msg)
	}
}
