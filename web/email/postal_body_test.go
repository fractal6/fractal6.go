/*
 * Fractale - Self-organisation for humans.
 * Copyright (C) 2026 Fractale Co
 *
 * This file is part of Fractale.
 *
 * This program is free software: you can redistribute it and/or modify
 * it under the terms of the GNU Affero General Public License as
 * published by the Free Software Foundation, either version 3 of the
 * License, or (at your option) any later version.
 *
 * This program is distributed in the hope that it will be useful,
 * but WITHOUT ANY WARRANTY; without even the implied warranty of
 * MERCHANTABILITY or FITNESS FOR A PARTICULAR PURPOSE.  See the
 * GNU Affero General Public License for more details.
 *
 * You should have received a copy of the GNU Affero General Public License
 * along with Fractale.  If not, see <http://www.gnu.org/licenses/>.
 */

// Wire-shape tests for the Postal JSON body built by buildPostalBody: they pin
// the encoding/json contract (no hand-rolled JSON template) and the quoting of
// the address headers carrying the user-controlled author name.

package email

import (
	"encoding/json"
	"net/mail"
	"strings"
	"testing"
)

func TestPostalBody_AddressHeaders(t *testing.T) {
	cases := []struct {
		name, author, kind, uid string
		wantReplyTo, wantRef    string
	}{
		{"tension", "Adrien D. (@dtrckd)", "tension", "0xT", "notifications+t0xT@test.example", "<tension/0xT@test.example>"},
		{"contract", "Adrien D. (@dtrckd)", "contract", "0xC", "notifications+c0xC@test.example", "<contract/0xC@test.example>"},
		{"no name", "@dtrckd", "tension", "0xT", "notifications+t0xT@test.example", "<tension/0xT@test.example>"},
		{"comma", "Doe, John (@jd)", "tension", "0xT", "notifications+t0xT@test.example", "<tension/0xT@test.example>"},
		{"double quote", `Jo "the" Doe (@jo)`, "tension", "0xT", "notifications+t0xT@test.example", "<tension/0xT@test.example>"},
		{"non-ascii", "Zoé Müller (@zoe)", "contract", "0xC", "notifications+c0xC@test.example", "<contract/0xC@test.example>"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			raw, err := buildPostalBody(c.author, "to@example", "subj", "", "", c.kind, c.uid, nil)
			if err != nil {
				t.Fatalf("marshal: %v", err)
			}
			var got struct {
				From    string            `json:"from"`
				ReplyTo string            `json:"reply_to"`
				Headers map[string]string `json:"headers"`
			}
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatalf("unmarshal: %v", err)
			}
			for _, h := range []struct{ value, wantAddr string }{
				{got.From, "notifications@test.example"},
				{got.ReplyTo, c.wantReplyTo},
			} {
				addr, err := mail.ParseAddress(h.value)
				if err != nil {
					t.Fatalf("ParseAddress(%q): %v", h.value, err)
				}
				if addr.Address != h.wantAddr {
					t.Errorf("address of %q = %q, want %q", h.value, addr.Address, h.wantAddr)
				}
				if addr.Name != c.author {
					t.Errorf("display name of %q = %q, want %q", h.value, addr.Name, c.author)
				}
			}
			// A comma in the name must not split Reply-To (the inbound routing key).
			if list, err := mail.ParseAddressList(got.ReplyTo); err != nil || len(list) != 1 {
				t.Errorf("ParseAddressList(%q) = %d addresses (err %v), want 1", got.ReplyTo, len(list), err)
			}
			for _, h := range []string{"In-Reply-To", "References"} {
				if got.Headers[h] != c.wantRef {
					t.Errorf("%s = %q, want %q", h, got.Headers[h], c.wantRef)
				}
			}
		})
	}
}

func TestPostalBody_OmitsAttachmentsWhenEmpty(t *testing.T) {
	raw, err := buildPostalBody("Alice", "to@example", "subj", "<p>hi</p>", "hi", "tension", "0xT", nil)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var got map[string]any
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if _, has := got["attachments"]; has {
		t.Errorf("attachments field should be omitted when slice is empty; body: %s", raw)
	}
	// Top-level keys we depend on are present.
	for _, k := range []string{"from", "reply_to", "to", "subject", "html_body", "plain_body", "headers"} {
		if _, has := got[k]; !has {
			t.Errorf("missing top-level key %q", k)
		}
	}
}

func TestPostalBody_BucketAOnly_HasContentID(t *testing.T) {
	atts := []postalAttachment{
		{Name: "paste.png", ContentType: "image/png", Data: "AAAA", ContentID: "0xF@test.example"},
	}
	raw, err := buildPostalBody("Alice", "to@example", "subj", "", "", "tension", "0xT", atts)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if !strings.Contains(string(raw), `"content_id":"0xF@test.example"`) {
		t.Errorf("expected content_id in body, got: %s", raw)
	}
}

func TestPostalBody_BucketBOnly_OmitsContentID(t *testing.T) {
	// content_id has `omitempty`; Bucket-B entries (no CID) must not surface
	// as `"content_id":""` — Postal interprets empty CID as inline anyway.
	atts := []postalAttachment{
		{Name: "report.pdf", ContentType: "application/pdf", Data: "AAAA"},
	}
	raw, err := buildPostalBody("Alice", "to@example", "subj", "", "", "tension", "0xT", atts)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	if strings.Contains(string(raw), `"content_id"`) {
		t.Errorf("expected content_id absent for plain attachment, got: %s", raw)
	}
}

func TestPostalBody_Mixed_KeepsBucketAndOrder(t *testing.T) {
	atts := []postalAttachment{
		{Name: "paste.png", ContentType: "image/png", Data: "B64", ContentID: "0x1@test.example"},
		{Name: "report.pdf", ContentType: "application/pdf", Data: "B64"},
	}
	raw, err := buildPostalBody("Alice", "to@example", "subj", "", "", "tension", "0xT", atts)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	// Bucket A entry must precede Bucket B.
	posA := strings.Index(string(raw), `"paste.png"`)
	posB := strings.Index(string(raw), `"report.pdf"`)
	if posA < 0 || posB < 0 || posA > posB {
		t.Errorf("expected Bucket A before B; raw: %s", raw)
	}
}

func TestPostalBody_SpecialCharsInSubject(t *testing.T) {
	// encoding/json must escape quote, newline, and unicode cleanly — the
	// reason we migrated off the hand-rolled %q template in the first place.
	in := `weird "subject" with \n control` + "\n" + `chars`
	raw, err := buildPostalBody("Alice", "to@example", in, "", "", "tension", "0xT", nil)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal(raw, &parsed); err != nil {
		t.Fatalf("body is not valid JSON: %v\nraw: %s", err, raw)
	}
	if parsed["subject"] != in {
		t.Errorf("subject round-trip mismatch; got %q, want %q", parsed["subject"], in)
	}
}
