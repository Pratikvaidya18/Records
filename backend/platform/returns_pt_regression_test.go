// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

import (
	"context"
	"strings"
	"testing"

	"interim-registers/render"
	"interim-registers/workforce"
)

// rgBlockingGen wraps the real generator but makes the renderer refuse, as
// the statutory renderer does for values it cannot print exactly (PG-L10).
type rgBlockingGen struct{ workforce.ReturnGenerator }

func (g rgBlockingGen) Generate(context.Context, workforce.ReturnOutputRequest) (*workforce.ReturnOutputResult, error) {
	return nil, &render.BlockedError{Blockers: []render.Blocker{{Code: "INVALID_TEXT", Field: "emp.name", Message: "Control characters cannot be printed."}}}
}

func TestReturnGenerateRendererBlockIsNamed422(t *testing.T) {
	e := returnsEnv(t)
	admin := e.login(personaEmail("company_admin"), DemoPassword)
	id := returnItem(t, admin, "2026-08", "2026-09", "Bengaluru HQ office", "Professional tax", "2026-08")
	// the real generator: PT on demo data never answers 500
	if r := admin.do("POST", "/returns/"+id+"/generate", map[string]any{}); r.Status >= 500 {
		t.Fatalf("PT generate: %d %s", r.Status, r.Body)
	}
	e.srv.SetReturnGenerator(rgBlockingGen{e.srv.retgen})
	r := admin.do("POST", "/returns/"+id+"/generate", map[string]any{})
	if r.Status != 422 || !strings.Contains(string(r.Body), "return_render_blocked") || !strings.Contains(string(r.Body), "INVALID_TEXT") {
		t.Fatalf("blocked render: %d %s", r.Status, r.Body)
	}
}
