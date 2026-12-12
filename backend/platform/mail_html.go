// Copyright (c) 2026 Karma Management Global Consulting Solutions Pvt Ltd. All rights reserved.

package platform

// Every letter is sent as a branded HTML mail plus the same words in plain
// text. The organisation edits the words. The logo, card and button are fixed
// so a welcome, a chaser and a reminder all look like Records.

import (
	_ "embed"
	"encoding/base64"
	"html"
	"io"
	"mime"
	"mime/multipart"
	"mime/quotedprintable"
	"net/textproto"
	"regexp"
	"strings"
)

//go:embed mail_logo.png
var mailLogoPNG []byte

const mailLogoCID = "logo@records"

var mailURLRe = regexp.MustCompile(`https?://[^\s<>"]+`)

// mailHTML wraps the editable plain-text letter in the Records card.
func mailHTML(body string) string {
	body = strings.ReplaceAll(body, "\r\n", "\n")
	link := ""
	if m := mailURLRe.FindString(body); m != "" {
		link = strings.TrimRight(m, ".,);")
	}
	var paras strings.Builder
	for _, block := range strings.Split(body, "\n\n") {
		block = strings.TrimSpace(block)
		if block == "" {
			continue
		}
		paras.WriteString(`<p style="margin:0 0 14px;font-family:Georgia,'Iowan Old Style',serif;font-size:16px;line-height:1.55;color:#29384A">` + mailInline(block) + `</p>`)
	}
	button := ""
	if link != "" {
		button = `<tr><td style="padding:6px 32px 8px"><a href="` + html.EscapeString(link) + `" style="display:inline-block;background:#15283F;color:#ffffff;font-family:Arial,Helvetica,sans-serif;font-size:15px;font-weight:600;line-height:1;text-decoration:none;padding:14px 22px;border-radius:8px">Open in Records</a></td></tr>`
	}
	pre := html.EscapeString(truncate(strings.Join(strings.Fields(body), " "), 90))
	return `<!DOCTYPE html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"></head>` +
		`<body style="margin:0;padding:0;background:#F5F7FA">` +
		`<div style="display:none;max-height:0;overflow:hidden;opacity:0">` + pre + `</div>` +
		`<table role="presentation" width="100%" cellpadding="0" cellspacing="0" style="background:#F5F7FA;padding:28px 12px"><tr><td align="center">` +
		`<table role="presentation" width="560" cellpadding="0" cellspacing="0" style="width:560px;max-width:560px;background:#ffffff;border:1px solid #E7EBF0;border-radius:16px">` +
		`<tr><td style="padding:28px 32px 18px">` +
		`<table role="presentation" cellpadding="0" cellspacing="0"><tr>` +
		`<td style="padding:0 14px 0 0;vertical-align:middle"><img src="cid:` + mailLogoCID + `" width="168" alt="ComplyMgmt.ai" style="display:block;width:168px;height:auto;border:0"></td>` +
		`<td style="padding:0 14px 0 0;vertical-align:middle"><div style="width:1px;height:28px;background:#E7EBF0;font-size:0;line-height:0">&nbsp;</div></td>` +
		`<td style="vertical-align:middle;font-family:Georgia,'Iowan Old Style',serif;font-size:20px;font-weight:600;color:#15283F">Records</td>` +
		`</tr></table>` +
		`<div style="height:3px;background:#DF5739;margin-top:18px;font-size:0;line-height:0">&nbsp;</div>` +
		`</td></tr>` +
		`<tr><td style="padding:8px 32px 4px">` + paras.String() + `</td></tr>` +
		button +
		`<tr><td style="padding:8px 32px 28px;font-family:Arial,Helvetica,sans-serif;font-size:12px;line-height:1.5;color:#5B6878">` +
		`Records Notification · ComplyMgmt.ai<br>This message does not include salary figures. Sign in to see the detail.` +
		`</td></tr></table>` +
		`<p style="font-family:Arial,Helvetica,sans-serif;font-size:11px;color:#8A94A1;margin:16px 0 0">Sent by Records. You are receiving this because reminders or an account notice is on for your role.</p>` +
		`</td></tr></table></body></html>`
}

// mailInline escapes one paragraph and turns addresses into links.
func mailInline(block string) string {
	var b strings.Builder
	rest := block
	for {
		loc := mailURLRe.FindStringIndex(rest)
		if loc == nil {
			b.WriteString(strings.ReplaceAll(html.EscapeString(rest), "\n", "<br>"))
			break
		}
		b.WriteString(strings.ReplaceAll(html.EscapeString(rest[:loc[0]]), "\n", "<br>"))
		u := strings.TrimRight(rest[loc[0]:loc[1]], ".,);")
		b.WriteString(`<a href="` + html.EscapeString(u) + `" style="color:#9E3F2C;text-decoration:underline">` + html.EscapeString(u) + `</a>`)
		rest = rest[loc[1]:]
	}
	return b.String()
}

// mailCompose builds a multipart/related message: plain text, HTML, and the logo.
func mailCompose(fromHeader, to, subject, plain, id string) string {
	var altBuf strings.Builder
	alt := multipart.NewWriter(&altBuf)
	writeQuoted(alt, "text/plain; charset=UTF-8", plain)
	writeQuoted(alt, "text/html; charset=UTF-8", mailHTML(plain))
	_ = alt.Close()

	var relBuf strings.Builder
	rel := multipart.NewWriter(&relBuf)
	hdr := textproto.MIMEHeader{}
	hdr.Set("Content-Type", "multipart/alternative; boundary="+alt.Boundary())
	pw, _ := rel.CreatePart(hdr)
	_, _ = io.WriteString(pw, altBuf.String())
	img := textproto.MIMEHeader{}
	img.Set("Content-Type", "image/png")
	img.Set("Content-Transfer-Encoding", "base64")
	img.Set("Content-ID", "<"+mailLogoCID+">")
	img.Set("Content-Disposition", `inline; filename="complymgmt.png"`)
	iw, _ := rel.CreatePart(img)
	writeWrappedBase64(iw, mailLogoPNG)
	_ = rel.Close()

	return "From: " + fromHeader + "\r\nTo: " + to + "\r\nSubject: " + mailSubject(subject) + "\r\nMessage-ID: <" + id + "@records>\r\n" +
		"MIME-Version: 1.0\r\nContent-Type: multipart/related; boundary=" + rel.Boundary() + "\r\n\r\n" + relBuf.String()
}

func mailSubject(s string) string {
	for _, r := range s {
		if r > 127 {
			return mime.QEncoding.Encode("utf-8", s)
		}
	}
	return s
}

func writeQuoted(w *multipart.Writer, ctype, body string) {
	h := textproto.MIMEHeader{}
	h.Set("Content-Type", ctype)
	h.Set("Content-Transfer-Encoding", "quoted-printable")
	pw, err := w.CreatePart(h)
	if err != nil {
		return
	}
	qp := quotedprintable.NewWriter(pw)
	_, _ = qp.Write([]byte(body))
	_ = qp.Close()
}

func writeWrappedBase64(w io.Writer, b []byte) {
	s := base64.StdEncoding.EncodeToString(b)
	for len(s) > 76 {
		_, _ = io.WriteString(w, s[:76]+"\r\n")
		s = s[76:]
	}
	if s != "" {
		_, _ = io.WriteString(w, s+"\r\n")
	}
}
