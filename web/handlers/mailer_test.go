/*
 * Fractale - Self-organisation for humans.
 * Copyright (C) 2026 Fractale Co
 */

package handlers

import (
	"bytes"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"
)

// SetTestPostalKey installs a webhook verification key for external-package integration tests.
func SetTestPostalKey(t *testing.T, key string) {
	t.Helper()
	previous := postalWebhookPK
	postalWebhookPK = key
	t.Cleanup(func() { postalWebhookPK = previous })
}

// TestInboundBody covers the wiring and order of the steps of inboundBody:
// structural HTML pre-pass, markdown conversion, text-level stripping. The
// rules themselves are tested in internal/tools/email_test.go.
func TestInboundBody(t *testing.T) {
	const (
		from = "jane.doe@example.com"
		// No sender address and no "-- " prefix: only the markup tells it is a signature.
		signature = `<div dir="ltr" class="gmail_signature" data-smartmail="gmail_signature">` +
			`<div dir="ltr"><b>Jane DOE</b><br>tel : 01 99 00 00 00</div></div>`
		quote = `<div class="gmail_quote gmail_quote_container"><div dir="ltr" class="gmail_attr">` +
			`On Thu, Dec 10, 2026 at 1:55 PM Alice &lt;<a href="mailto:notifications@example.com">notifications@example.com</a>&gt; wrote:<br></div>` +
			`<blockquote class="gmail_quote" style="margin:0 0 0 .8ex;border-left:1px #ccc solid;padding-left:1ex">` +
			`<p>What do you think?</p></blockquote></div>`
	)

	cases := []struct {
		name, html, plain string
		want              string
		sigCIDs           []string
	}{
		{name: "html preferred over plain", html: `<p>HTML reply</p>`, plain: "Plain reply\n", want: "HTML reply"},
		{
			// Fails when the pre-pass is bypassed: the text-level rules cannot see this signature.
			name: "signature known by markup only",
			html: `<div dir="ltr">I agree with Bob</div><div><br clear="all"></div>` + signature + `<br>` + quote,
			want: "I agree with Bob",
		},
		{
			// No client markup: only the text-level pass, run on the converted HTML, drops it.
			name: "signature known by the sender address only",
			html: `<p>I agree with Bob</p><p>Jane Doe<br><a href="mailto:jane.doe@example.com">jane.doe@example.com</a></p>`,
			want: "I agree with Bob",
		},
		{
			// Outlook marks neither its header nor the quote: only our address, passed by inboundBody, cuts them.
			name: "quote known by our address only",
			html: `<div>I agree with Bob</div><hr><div><b>From:</b> Alice &lt;notifications@` + serverDomain + `&gt;<br><b>Subject:</b> Budget</div>` +
				`<div><p>What do you think?</p>—<div>You are receiving this because you are subscribed to this tension.</div></div>`,
			want: "I agree with Bob",
		},
		{
			// Tagged Reply-To address matches the untagged notifier passed by inboundBody.
			name: "quote known by tagged notifier address",
			html: `<div>I agree with Bob</div><hr><div><b>From:</b> Alice &lt;notifications+t0x1@` + serverDomain + `&gt;<br><b>Subject:</b> Budget</div>` +
				`<div><p>What do you think?</p>—<div>You are receiving this because you are subscribed to this tension.</div></div>`,
			want: "I agree with Bob",
		},
		{
			// Its attachment is dropped from these tokens, see dropSignatureAttachments.
			name:    "signature image reported by cid",
			html:    `<div>I agree with Bob</div><div class="gmail_signature">Jane Doe<img src="cid:logo.png@example.com"></div>`,
			want:    "I agree with Bob",
			sigCIDs: []string{"logo.png@example.com"},
		},
		{
			// Fails when the signature found by the pre-pass is not reported: the phone number would be masked.
			name: "phone number kept once the signature is removed",
			html: `<div dir="ltr">Call me on 01 99 00 00 00</div>` + signature,
			want: "Call me on 01 99 00 00 00",
		},
		{
			name: "phone number masked without signature",
			html: `<p>I agree with Bob</p><p>Jane Doe<br>01 99 00 00 00</p>`,
			want: "I agree with Bob\n\nJane Doe  \n** ** ** ** 00",
		},
		{
			// An empty HTML result must not fall back to the plain part.
			name:  "signature and quote only",
			html:  `<div><br clear="all"></div>` + signature + `<br>` + quote,
			plain: "Reply present in the plain part only",
			want:  "",
		},
		{
			name:  "blank html uses plain",
			html:  " \n",
			plain: "Plain reply\n\nOn Thu, Dec 10, 2026 at 1:55 PM Alice (@alice) <notifications@example.com> wrote:\n> What do you think?\n> —\n> You are receiving this because you are subscribed to this tension.\n",
			want:  "Plain reply",
		},
		{name: "blank plain", plain: " \n\n", want: ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, sigCIDs := inboundBody(EmailForm{From: from, HtmlMsg: c.html, Msg: c.plain})
			if got != c.want {
				t.Errorf("inboundBody = %q, want %q", got, c.want)
			}
			if !slices.Equal(sigCIDs, c.sigCIDs) {
				t.Errorf("signature cids = %q, want %q", sigCIDs, c.sigCIDs)
			}
		})
	}
}

// TestDecodeInboundEmail covers what is settled before the handlers go on: an
// automatic mail is acknowledged and ignored, the signature images leave the
// attachments.
func TestDecodeInboundEmail(t *testing.T) {
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	publicKey, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	SetTestPostalKey(t, base64.StdEncoding.EncodeToString(publicKey))

	for _, c := range []struct {
		name          string
		autoSubmitted any // nil is sent as JSON null, as Postal does
		ok            bool
	}{
		{"no header", nil, true},
		{"explicit no", "no", true},
		{"auto-replied", "auto-replied", false},
		{"other case and spaces", " Auto-Generated ", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			body, err := json.Marshal(map[string]any{
				"mail_from": "jane.doe@example.com", "auto_submitted": c.autoSubmitted,
				"html_body":   `<div>I agree with Bob</div><div class="gmail_signature">Jane Doe<img src="cid:logo.png@example.com"></div>`,
				"attachments": []map[string]string{{"filename": "logo.png"}, {"filename": "report.pdf"}},
			})
			if err != nil {
				t.Fatal(err)
			}
			digest := sha1.Sum(body)
			signature, err := rsa.SignPKCS1v15(rand.Reader, key, crypto.SHA1, digest[:])
			if err != nil {
				t.Fatal(err)
			}
			req := httptest.NewRequest(http.MethodPost, "/notifications", bytes.NewReader(body))
			req.Header.Set("X-Postal-Signature", base64.StdEncoding.EncodeToString(signature))
			rr := httptest.NewRecorder()

			form, msg, ok := decodeInboundEmail(rr, req)
			if ok != c.ok || rr.Code != http.StatusOK || rr.Body.Len() != 0 {
				t.Fatalf("ok = %v, want %v; response %d %q", ok, c.ok, rr.Code, rr.Body.String())
			}
			if !ok {
				return
			}
			if msg != "I agree with Bob" || len(form.Attachments) != 1 || form.Attachments[0].Filename != "report.pdf" {
				t.Errorf("msg = %q, attachments = %+v; want the reply and report.pdf only", msg, form.Attachments)
			}
		})
	}
}

// TestParseReplyTarget covers inbound-reply routing (Reply-To tag, then
// References). Both are sender-controlled, so the parser must reject anything
// that isn't a well-formed uid (it feeds DQL uid() roots downstream) and must
// not panic on malformed input.
func TestParseReplyTarget(t *testing.T) {
	cases := []struct {
		name, rcpt, refs string
		wantTid          string
		wantCid          string
		wantErr          bool
	}{
		// Reply-To tag
		{name: "tension tag", rcpt: "notifications+t0x123@fractale.co", wantTid: "0x123"},
		{name: "contract tag", rcpt: "notifications+c0xabc@fractale.co", wantCid: "0xabc"},
		{name: "tag wins over refs", rcpt: "notifications+t0x1@d", refs: "<tension/0x2@d>", wantTid: "0x1"},
		{name: "no tag falls back to refs", rcpt: "notifications@d", refs: "<contract/0x2@d>", wantCid: "0x2"},
		{name: "unknown tag falls back to refs", rcpt: "notifications+foo@d", refs: "<tension/0x2@d>", wantTid: "0x2"},
		{name: "empty tag id falls back to refs", rcpt: "notifications+t@d", refs: "<tension/0x2@d>", wantTid: "0x2"},
		{name: "no tag no refs", rcpt: "notifications@d"},
		{name: "non-hex tag", rcpt: "notifications+tabc@d", wantErr: true},
		{name: "comma list tag", rcpt: "notifications+t0x1,0x2@d", wantErr: true},

		// References
		{name: "tension ref", refs: "<tension/0x123@fractale.co>", wantTid: "0x123"},
		{name: "contract ref", refs: "<contract/0xabc@fractale.co>", wantCid: "0xabc"},
		{name: "picks first of many", refs: "<other/x@d> <tension/0x1@d> <contract/0x2@d>", wantTid: "0x1"},
		{name: "no reference", refs: ""},
		{name: "unrelated reference", refs: "<CAF=abc123@mail.gmail.com>"},

		// Missing "@" used to panic on l[8:strings.Index(l,"@")] (index -1).
		{name: "no at sign", refs: "<tension/0x123>"},
		{name: "no at sign contract", refs: "<contract/0x123>"},

		// uid() accepts comma lists, so a forged header must not widen the query.
		{name: "comma list tid", refs: "<tension/0x1,0x2@d>", wantErr: true},
		{name: "comma list cid", refs: "<contract/0x1,0x2@d>", wantErr: true},
		{name: "non-hex tid", refs: "<tension/abc@d>", wantErr: true},
		{name: "empty tid", refs: "<tension/@d>"},
		{name: "quote breakout", refs: `<tension/0x1"){q(func:uid(0x2@d>`, wantErr: true},
		// contractid form ({tid}#{event}#old#new) reaches eq(Contract.contractid)
		// unquoted-safe, but is not a uid and never appears in our outbound mails.
		{name: "contractid form", refs: "<contract/0x1#Created##@d>", wantErr: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			tid, cid, err := parseReplyTarget(c.rcpt, c.refs)
			if (err != nil) != c.wantErr {
				t.Fatalf("err = %v, wantErr = %v", err, c.wantErr)
			}
			if tid != c.wantTid {
				t.Errorf("tid = %q, want %q", tid, c.wantTid)
			}
			if cid != c.wantCid {
				t.Errorf("cid = %q, want %q", cid, c.wantCid)
			}
		})
	}
}
