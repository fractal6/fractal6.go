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

package tools_test

import (
	"slices"
	"testing"

	. "fractale/fractal6.go/internal/tools"
)

// gmailReplyHTML is the HTML part of a captured Gmail reply (anonymised):
// signature without "-- " delimiter, French quote header with no-break spaces.
const gmailReplyHTML = `<div dir="auto">Sounds good to me` + "\u00a0" + `</div><div><br clear="all"><br clear="all"><div>` +
	`<div dir="ltr" class="gmail_signature" data-smartmail="gmail_signature"><div dir="ltr"><div><div dir="ltr"><div><div dir="ltr"><div><div><div><div><div>` +
	`<div><b>Jane DOE</b></div><div style="margin-left:40px"><div><span style="color:rgb(68,68,68)"><b>tel :</b> 01 99 00 00 00<br></span></div>` +
	`<span style="color:rgb(68,68,68)"><b>@ :</b> <a href="mailto:jane.doe@example.com" target="_blank">jane.doe@example.com</a></span><span style="color:rgb(68,68,68)"></span></div>` +
	`</div></div></div></div></div></div></div></div></div></div></div></div></div>` +
	`<div><br><div class="gmail_quote gmail_quote_container"><div dir="ltr" class="gmail_attr">Le` + "\u00a0" + `jeu. 10 déc. 2026 à 13:55, Alice &lt;<a href="mailto:notifications@example.com">notifications@example.com</a>&gt; a écrit` + "\u00a0" + `:<br></div>` +
	`<blockquote class="gmail_quote" style="margin:0 0 0 .8ex;border-left:1px #ccc solid;padding-left:1ex">` + "\n      \n" +
	`    <div> <p>What do you think?</p><p><img></p>—` + "\n" +
	`    <div style="color:#666;font-size:small">You are receiving this because you have role in this circle.<br>` + "\n" +
	`    <a href="https://example.com/tension/org/0x1?eid=0x2&amp;goto=2026-12-10T12:55:40Z" target="_blank">View it on Fractale</a> or reply to this email directly.</div> </div>` + "\n" +
	`    </blockquote></div></div>` + "\n"

// TestStripEmailHTML exercises the inbound HTML path:
// raw reply HTML -> StripEmailHTML -> HTMLToMarkdown (-> StripEmailQuote).
func TestStripEmailHTML(t *testing.T) {
	const (
		from     = "jane.doe@example.com"
		notifier = "notifications@example.com"
		gmailSig = `<div dir="ltr" class="gmail_signature" data-smartmail="gmail_signature"><div dir="ltr"><b>Jane DOE</b>` +
			`<div><b>tel :</b> 01 99 00 00 00<br><a href="mailto:jane.doe@example.com">jane.doe@example.com</a></div></div></div>`
		gmailAttr = `<div dir="ltr" class="gmail_attr">On Thu, Dec 10, 2026 at 1:55 PM Alice &lt;<a href="mailto:notifications@example.com">notifications@example.com</a>&gt; wrote:<br></div>`
		// The same line once converted, where the quote is expected to stay.
		gmailAttrMd = "On Thu, Dec 10, 2026 at 1:55 PM Alice <[notifications@example.com](mailto:notifications@example.com)> wrote:"
		// A quote header no client class marks.
		plainHeader   = `<div>Le jeu. 23 avr. 2026 à 05:49, Alice D. &lt;notifications@example.com&gt; a écrit :</div>`
		plainHeaderMd = "Le jeu. 23 avr. 2026 à 05:49, Alice D. <notifications@example.com> a écrit :"
	)

	tests := []struct {
		name string
		html string
		md   string // HTMLToMarkdown(StripEmailHTML(html))
		// cid tokens of the images of the removed signatures.
		sigCIDs []string
		// End result StripEmailQuote(md, from, notifier, signed), checked when set.
		reply string
	}{
		{
			name:  "gmail fixture: signature without delimiter above the quote",
			html:  gmailReplyHTML,
			md:    "Sounds good to me",
			reply: "Sounds good to me",
		},
		{
			// No <br> separator between the reply and the gmail_attr quote header.
			name: "gmail reply without br between reply and quote",
			html: `<div dir="ltr">Yes, it's fine.</div>` +
				`<div class="gmail_quote gmail_quote_container">` +
				`<div dir="ltr" class="gmail_attr">Le jeu. 23 avr. 2026 à 05:49, Alice D. &lt;<a href="mailto:notifications@example.com">notifications@example.com</a>&gt; a écrit :<br></div>` +
				`<blockquote class="gmail_quote">Hi @bob.doe, is it ok for you?<br>— <br>You are receiving this because you have been mentionned.<br><a href="https://fractale.co/tension/x/y">View it on Fractale</a> or reply to this email directly.</blockquote>` +
				`</div>`,
			md:    "Yes, it's fine.",
			reply: "Yes, it's fine.",
		},
		{
			name: "gmail reply with br between reply and quote",
			html: `<div dir="ltr">Yes, it's fine.</div><br>` +
				`<div class="gmail_quote">` +
				`<div dir="ltr" class="gmail_attr">Le jeu. 23 avr. 2026 à 05:49, Alice D. &lt;notifications@example.com&gt; a écrit :<br></div>` +
				`<blockquote class="gmail_quote">Hi @bob.doe, short message.<br>— <br>You are receiving this because you have been mentionned.</blockquote>` +
				`</div>`,
			md:    "Yes, it's fine.",
			reply: "Yes, it's fine.",
		},
		{
			name: "gmail signature with prefix span",
			html: `<div dir="ltr">Sounds good to me</div><div><br clear="all"></div>` +
				`<div><span class="gmail_signature_prefix">-- </span><br>` + gmailSig + `</div>`,
			md:    "Sounds good to me",
			reply: "Sounds good to me",
		},
		{
			// Gmail's default placement: the signature must not count as a reply below the quote.
			name: "gmail signature below the quote",
			html: `<div dir="ltr">Sounds good to me</div><br>` +
				`<div class="gmail_quote gmail_quote_container">` + gmailAttr +
				`<blockquote class="gmail_quote" style="margin:0 0 0 .8ex">What do you think?</blockquote></div>` +
				`<div><br clear="all"></div><span class="gmail_signature_prefix">-- </span><br>` + gmailSig,
			md:    "Sounds good to me",
			reply: "Sounds good to me",
		},
		{
			// The reply sits inside the gmail_quote wrapper, between split blockquotes.
			name: "gmail inline reply keeps the quotes",
			html: `<div dir="ltr"><div class="gmail_quote gmail_quote_container">` + gmailAttr +
				`<blockquote class="gmail_quote"><div>First question?</div></blockquote>` +
				`<div><br></div><div>Yes.</div><div><br></div>` +
				`<blockquote class="gmail_quote"><div>Second question?</div></blockquote>` +
				`<div><br></div><div>No.</div></div></div>`,
			md: gmailAttrMd + "\n\n> First question?\n\nYes.\n\n> Second question?\n\nNo.",
		},
		{
			// Inline reply to a notification: Fractale footer inside the second blockquote must not trigger stripping.
			name: "gmail inline reply to a notification keeps the quotes",
			html: `<div dir="ltr"><div class="gmail_quote gmail_quote_container">` + gmailAttr +
				`<blockquote class="gmail_quote"><p>First question?</p></blockquote>` +
				`<div><br></div><div>Yes.</div><div><br></div>` +
				`<blockquote class="gmail_quote"><p>Second question?</p>—` +
				`<div style="color:#666;font-size:small">You are receiving this because you are subscribed to this tension.<br>` +
				`<a href="https://example.com/tension/org/0x1">View it on Fractale</a> or reply to this email directly.</div></blockquote>` +
				`<div><br></div><div>No.</div></div></div>`,
			md: gmailAttrMd + "\n\n> First question?\n\nYes.\n\n> Second question?\n> —  \n> You are receiving this because you are subscribed to this tension.  \n" +
				"> [View it on Fractale](https://example.com/tension/org/0x1) or reply to this email directly.\n\nNo.",
			reply: gmailAttrMd + "\n\n> First question?\n\nYes.\n\n> Second question?\n> —  \n> You are receiving this because you are subscribed to this tension.  \n" +
				"> [View it on Fractale](https://example.com/tension/org/0x1) or reply to this email directly.\n\nNo.",
		},
		{
			name: "gmail forward keeps the forwarded body",
			html: `<div dir="ltr"><div class="gmail_quote gmail_quote_container">` +
				`<div dir="ltr" class="gmail_attr">---------- Forwarded message ---------<br>` +
				`From: <strong class="gmail_sendername" dir="auto">Bob</strong> <span dir="auto">&lt;<a href="mailto:bob@example.com">bob@example.com</a>&gt;</span><br>` +
				`Subject: Budget<br></div><br><br>` +
				`<div dir="ltr">Here is the budget proposal.</div></div></div>`,
			md: "---------- Forwarded message ---------  \n" +
				"From: **Bob** <[bob@example.com](mailto:bob@example.com)>  \n" +
				"Subject: Budget\n\n" +
				"Here is the budget proposal.",
		},
		{
			// Source indentation must not survive: 4+ leading spaces is a markdown code block.
			name: "thunderbird indented html reply",
			html: `<!DOCTYPE html>
<html>
  <head>
    <meta http-equiv="Content-Type" content="text/html; charset=UTF-8">
  </head>
  <body style="padding-bottom: 1px;">
    Okay, first line of the reply...<br>
    <br>
    Meanwhile, the thing is waiting for review, visible
    here :
<a class="moz-txt-link-freetext" href="https://example.com/apps/1">https://example.com/apps/1</a><br>
    <br>
    We should get an email, then you should be able to test
    it.<br>
    <br>
    bob<br>
    <br>
    <div class="moz-cite-prefix">On 10/2/26 11:25 PM, @alice
      wrote:<br>
    </div>
    <blockquote type="cite" cite="mid:xxx@example.com">
      <meta charset="utf-8">
      <p>original message that was
        wrapped by the client</p>
      <div
style="margin-top:1em;color:#666;font-size:small">Attachments:<br>
        <a href="https://example.com/file/0x1"
          moz-do-not-send="true">screenshot.png</a> (330.6 KB)<br>
      </div>
      —
      <div style="color:#666;font-size:small">You are receiving this
        because you are subscribed to this tension.<br>
        <a href="https://example.com/tension/org/0x2?eid=0x3"
          moz-do-not-send="true">View it on Fractale</a>, reply to this
        email directly, or <a
href="https://example.com/tension/org/0x2?unsubscribe=email"
          moz-do-not-send="true">unsubscribe</a>.</div>
    </blockquote>
    <br>
  </body>
</html>`,
			md: "Okay, first line of the reply...\n\n" +
				"Meanwhile, the thing is waiting for review, visible here : [https://example.com/apps/1](https://example.com/apps/1)\n\n" +
				"We should get an email, then you should be able to test it.\n\n" +
				"bob",
			reply: "Okay, first line of the reply...\n\n" +
				"Meanwhile, the thing is waiting for review, visible here : [https://example.com/apps/1](https://example.com/apps/1)\n\n" +
				"We should get an email, then you should be able to test it.\n\n" +
				"bob",
		},
		{
			name: "thunderbird top-post with signature",
			html: `<!DOCTYPE html>
<html>
  <head>
    <meta http-equiv="Content-Type" content="text/html; charset=UTF-8">
  </head>
  <body>
    Okay, sounds good.<br>
    <br>
    <div class="moz-signature">-- <br>
      Bob<br>
      +00 0 00 00 00 00</div>
    <div class="moz-cite-prefix">On 10/2/26 11:25 PM, @alice
      wrote:<br>
    </div>
    <blockquote type="cite" cite="mid:xxx@example.com">
      <meta charset="utf-8">
      <p>original message that was
        wrapped by the client</p>
      —
      <div style="color:#666;font-size:small">You are receiving this
        because you are subscribed to this tension.<br>
        <a href="https://example.com/tension/org/0x2?eid=0x3"
          moz-do-not-send="true">View it on Fractale</a> or reply to this
        email directly.</div>
    </blockquote>
    <br>
  </body>
</html>`,
			md:    "Okay, sounds good.",
			reply: "Okay, sounds good.",
		},
		{
			// Content follows the quote: left to StripEmailQuote, which keeps a quote without our footer.
			name: "thunderbird bottom-post keeps the quote",
			html: `<html>
  <head>
    <meta http-equiv="Content-Type" content="text/html; charset=UTF-8">
  </head>
  <body>
    <div class="moz-cite-prefix">On 10/2/26 11:25 PM, @alice
      wrote:<br>
    </div>
    <blockquote type="cite" cite="mid:xxx@example.com">
      <p>original message</p>
    </blockquote>
    Okay, sounds good.<br>
  </body>
</html>`,
			md:    "On 10/2/26 11:25 PM, @alice wrote:\n\n> original message\n\nOkay, sounds good.",
			reply: "On 10/2/26 11:25 PM, @alice wrote:\n\n> original message\n\nOkay, sounds good.",
		},
		{
			// The Fractale footer in the quote must not cut the reply below it.
			name: "thunderbird bottom-post of a notification keeps the reply",
			html: `<html>
  <head>
    <meta http-equiv="Content-Type" content="text/html; charset=UTF-8">
  </head>
  <body>
    <div class="moz-cite-prefix">On 10/2/26 11:25 PM, @alice
      wrote:<br>
    </div>
    <blockquote type="cite" cite="mid:xxx@example.com">
      <meta charset="utf-8">
      <p>What do you think?</p>
      —
      <div style="color:#666;font-size:small">You are receiving this
        because you are subscribed to this tension.<br>
        <a href="https://example.com/tension/org/0x2?eid=0x3"
          moz-do-not-send="true">View it on Fractale</a> or reply to this
        email directly.</div>
    </blockquote>
    Okay, sounds good.<br>
  </body>
</html>`,
			md: "On 10/2/26 11:25 PM, @alice wrote:\n\n> What do you think?\n" +
				"> —   \n> You are receiving this because you are subscribed to this tension.  \n" +
				"> [View it on Fractale](https://example.com/tension/org/0x2?eid=0x3) or reply to this email directly.\n\n" +
				"Okay, sounds good.",
			reply: "Okay, sounds good.",
		},
		{
			// No <br> above the kept quote: its header must still open a paragraph.
			name: "gmail reply above and below a kept quote",
			html: `<div dir="ltr">Top text</div><div class="gmail_quote gmail_quote_container">` + gmailAttr +
				`<blockquote class="gmail_quote">Question?</blockquote><div>Bottom text</div></div>`,
			md:    "Top text\n\n" + gmailAttrMd + "\n\n> Question?\n\nBottom text",
			reply: "Top text\n\n" + gmailAttrMd + "\n\n> Question?\n\nBottom text",
		},
		{
			name: "thunderbird reply above and below a kept quote",
			html: `Okay for the first point.<div class="moz-cite-prefix">On 10/2/26 11:25 PM, @alice wrote:<br></div>` +
				`<blockquote type="cite"><p>original</p></blockquote>And this for the rest.`,
			md:    "Okay for the first point.\n\nOn 10/2/26 11:25 PM, @alice wrote:\n\n> original\n\nAnd this for the rest.",
			reply: "Okay for the first point.\n\nOn 10/2/26 11:25 PM, @alice wrote:\n\n> original\n\nAnd this for the rest.",
		},
		{
			// A tracking pixel below the quote keeps it for the text pass, which needs the header on its own line.
			name: "gmail top-post of a notification with a trailing image",
			html: `<div dir="ltr">Sounds good to me</div><div class="gmail_quote gmail_quote_container">` + gmailAttr +
				`<blockquote class="gmail_quote">What do you think?—<p>You are receiving this because you are subscribed.</p></blockquote></div>` +
				`<img src="https://t.example/p.gif" width="1" height="1">`,
			md: "Sounds good to me\n\n" + gmailAttrMd + "\n\n> What do you think?—\n> You are receiving this because you are subscribed.\n\n" +
				"![](https://t.example/p.gif)",
			reply: "Sounds good to me\n\n![](https://t.example/p.gif)",
		},
		{
			// No client class: the pre-pass keeps all, the header reaches the text pass on its own line.
			// Without our footer the quote is kept: a header alone does not make it one of our notifications.
			name: "unmarked reply above header and quote without our footer kept",
			html: `<div>Yes, it's fine.</div>` + plainHeader +
				`<blockquote>Hi @bob.doe, message content.</blockquote>`,
			md:    "Yes, it's fine.  \n" + plainHeaderMd + "\n\n> Hi @bob.doe, message content.",
			reply: "Yes, it's fine.  \n" + plainHeaderMd + "\n\n> Hi @bob.doe, message content.",
		},
		{
			name: "unmarked reply above header and quoted notification",
			html: `<div>Yes, it's fine.</div>` + plainHeader +
				`<blockquote>Hi @bob.doe, message content.—<div>You are receiving this because you have been mentionned.<br>` +
				`<a href="https://example.com/tension/x/y">View it on Fractale</a> or reply to this email directly.</div></blockquote>`,
			md: "Yes, it's fine.  \n" + plainHeaderMd + "\n\n> Hi @bob.doe, message content.—  \n" +
				"> You are receiving this because you have been mentionned.  \n" +
				"> [View it on Fractale](https://example.com/tension/x/y) or reply to this email directly.",
			reply: "Yes, it's fine.",
		},
		{
			// Outlook-like: neither class nor blockquote.
			name: "unmarked reply above header and unquoted notification",
			html: `<div>Yes, it's fine.</div><div>On Thu, Dec 10, 2026 at 1:55 PM, Alice &lt;notifications@example.com&gt; wrote:</div>` +
				`<div><p>What do you think?</p>—<div>You are receiving this because you are subscribed to this tension.<br>` +
				`<a href="https://example.com/tension/org/0x1">View it on Fractale</a> or reply to this email directly.</div></div>`,
			md: "Yes, it's fine.  \nOn Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n\n" +
				"What do you think?\n—  \nYou are receiving this because you are subscribed to this tension.  \n" +
				"[View it on Fractale](https://example.com/tension/org/0x1) or reply to this email directly.",
			reply: "Yes, it's fine.",
		},
		{
			name: "unmarked reply above header naming the author by username",
			html: `<div>Yes, it's fine.</div><div>On Thu, Dec 10, 2026 at 1:55 PM, Alice (@alice) wrote:</div>` +
				`<blockquote>Hi @bob.doe, message content.—<div>You are receiving this because you have been mentionned.</div></blockquote>`,
			md: "Yes, it's fine.  \nOn Thu, Dec 10, 2026 at 1:55 PM, Alice (@alice) wrote:\n\n> Hi @bob.doe, message content.—  \n" +
				"> You are receiving this because you have been mentionned.",
			reply: "Yes, it's fine.",
		},
		{
			// A layout table wrapping the mail: the header must not be joined to the reply of its cell.
			name: "unmarked reply above header and quote in a table cell",
			html: `<table><tr><td><p>Yes, it's fine.</p>` + plainHeader +
				`<blockquote>Hi @bob.doe, message content.—<div>You are receiving this because you have been mentionned.</div></blockquote></td></tr></table>`,
			md: "| Yes, it's fine.\n" + plainHeaderMd + "\n\n> Hi @bob.doe, message content.—  \n" +
				"> You are receiving this because you have been mentionned. |",
			reply: "| Yes, it's fine.",
		},
		{
			name:  "gmail multi-line reply",
			html:  `<div dir="ltr">First line<div>Second line</div><div><br></div><div>Third line</div></div>`,
			md:    "First line  \nSecond line\n\nThird line",
			reply: "First line  \nSecond line\n\nThird line",
		},
		{
			name: "class containing a marker as substring is kept",
			html: `<p>Sounds good to me</p><p class="not_gmail_signature_x">Kept line</p>`,
			md:   "Sounds good to me\n\nKept line",
		},
		{
			name: "image-only top-post keeps the image",
			html: `<div dir="ltr"><img src="https://example.com/a.png" alt="plan"><br></div><br>` +
				`<div class="gmail_quote gmail_quote_container">` + gmailAttr +
				`<blockquote class="gmail_quote">What do you think?</blockquote></div>`,
			md:    "![plan](https://example.com/a.png)",
			reply: "![plan](https://example.com/a.png)",
		},
		{
			name: "only signature and quote yields empty",
			html: `<div><br clear="all"></div>` + gmailSig + `<br>` +
				`<div class="gmail_quote gmail_quote_container">` + gmailAttr +
				`<blockquote class="gmail_quote">What do you think?</blockquote></div>`,
			md: "",
		},
		{
			// Synthetic markup, not captured mails: covers the id and remaining class markers.
			name: "outlook, proton and yahoo markers",
			html: `<div>Sounds good to me</div>` +
				`<div id="Signature">Jane Doe</div>` +
				`<div id="ms-outlook-mobile-signature-1">Sent from my phone</div>` +
				`<div class="protonmail_signature_block">Jane Doe</div>` +
				`<div class="yahoo_quoted">On Thursday, @alice wrote:<div>What do you think?</div></div>` +
				`<div class="protonmail_quote">What do you think?</div>`,
			md: "Sounds good to me",
		},
		{
			// Only the signature's embedded images: not its remote one, nor those of the reply and of the quote.
			name: "signature images are reported by cid",
			html: `<div dir="ltr">See <img src="cid:paste@example.com" alt="plan"></div>` +
				`<div class="gmail_signature">Jane Doe<br><img src="cid:logo.png@example.com"><img src="https://example.com/badge.png">` +
				`<div><img src="cid:banner@example.com"><img src="cid:logo.png@example.com"></div></div>` +
				`<div class="gmail_quote gmail_quote_container">` + gmailAttr +
				`<blockquote class="gmail_quote">What do you think?<img src="cid:quoted@example.com"></blockquote></div>`,
			md:      "See ![plan](cid:paste@example.com)",
			sigCIDs: []string{"logo.png@example.com", "banner@example.com"},
		},
		{
			// Its attachment is still needed by the kept image.
			name: "signature image also shown in the reply is not reported",
			html: `<div>Our new logo: <img src="cid:logo.png@example.com"></div>` +
				`<div class="moz-signature">-- <br>Jane Doe<br><img src="cid:logo.png@example.com"></div>`,
			md: "Our new logo: ![](cid:logo.png@example.com)",
		},
		{
			name: "empty input",
			html: "",
			md:   "",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stripped, signed, sigCIDs, err := StripEmailHTML(tt.html)
			if err != nil {
				t.Fatalf("StripEmailHTML error: %v", err)
			}
			if !slices.Equal(sigCIDs, tt.sigCIDs) {
				t.Errorf("signature cids = %q, want %q", sigCIDs, tt.sigCIDs)
			}
			md, err := HTMLToMarkdown(stripped)
			if err != nil {
				t.Fatalf("HTMLToMarkdown error: %v", err)
			}
			if md != tt.md {
				t.Errorf("HTMLToMarkdown(StripEmailHTML(html)):\n  got:  %q\n  want: %q", md, tt.md)
			}
			if tt.reply == "" {
				return
			}
			if got := StripEmailQuote(md, from, notifier, signed); got != tt.reply {
				t.Errorf("StripEmailQuote(md):\n  got:  %q\n  want: %q", got, tt.reply)
			}
		})
	}
}

func TestStripEmailQuote(t *testing.T) {
	const (
		notifier  = "notifications@example.com"
		ourFooter = "—\nYou are receiving this because you are subscribed to this tension.\nView it on Fractale or reply to this email directly."
		// Outlook's plain-text reply to a notification: no known quote header, no ">" marker.
		outlookBlock = "From: Alice <notifications@example.com>\nSent: Thursday, December 10, 2026 1:55 PM\nTo: jane.doe@example.com\nSubject: [org] Budget\n\nWhat do you think?"
		outlookReply = "Sounds good to me.\n\n________________________________\n" + outlookBlock + "\n" + ourFooter
	)

	tests := []struct {
		name     string
		input    string
		from     string
		expected string
	}{
		{
			name:     "no quote",
			input:    "Hello, this is my reply.",
			expected: "Hello, this is my reply.",
		},
		{
			name:     "english quote at end",
			input:    "Here is my reply.\n\nOn Mon, 27 Mar 2026 at 10:00, @alice <alice@example.com> wrote:\n> Original message\n> second line\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Here is my reply.",
		},
		{
			name:     "french quote at end",
			input:    "Voici ma réponse.\n\nLe lun. 27 mars 2026 à 10:00, @alice <alice@example.com> a écrit :\n> Message original\n> deuxième ligne\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Voici ma réponse.",
		},
		{
			name:     "french ecrit without accent",
			input:    "Ma réponse.\n\nLe 27 mars 2026, @bob a ecrit:\n> texte\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Ma réponse.",
		},
		{
			name:     "german quote at end",
			input:    "Meine Antwort.\n\nAm 27.03.2026 um 10:00 schrieb @alice <alice@example.com>:\n> Original Nachricht\n> zweite Zeile\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Meine Antwort.",
		},
		{
			name:     "spanish quote at end",
			input:    "Mi respuesta.\n\nEl lun, 27 mar 2026 a las 10:00, @alice <alice@example.com> escribió:\n> Mensaje original\n> segunda línea\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Mi respuesta.",
		},
		{
			name:     "spanish escribio without accent",
			input:    "Mi respuesta.\n\nEl 27 mar 2026, @bob escribio:\n> texto\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Mi respuesta.",
		},
		{
			name:     "italian quote at end",
			input:    "La mia risposta.\n\nIl lun 27 mar 2026 alle 10:00 @alice <alice@example.com> ha scritto:\n> Messaggio originale\n> seconda riga\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "La mia risposta.",
		},
		{
			name:     "quote at start with > lines",
			input:    "On Mon, 27 Mar 2026, @alice wrote:\n> quoted line\n> another quoted\n> —\n> You are receiving this because you are subscribed to this tension.\n\nMy actual reply here.",
			expected: "My actual reply here.",
		},
		{
			name:     "quote in the middle not stripped",
			input:    "Before.\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> quoted\n\nAfter this line.",
			expected: "Before.\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> quoted\n\nAfter this line.",
		},
		{
			name:     "blank lines between quoted lines at end",
			input:    "Reply.\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> line 1\n\n> line 2\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Reply.",
		},
		{
			name:     "only quote yields empty",
			input:    "On Mon, 27 Mar 2026, @alice wrote:\n> everything is quoted\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "",
		},
		{
			name:     "only nested quotes yields empty",
			input:    "On Mon, 27 Mar 2026, @alice wrote:\n> quoted\n> On Sun, 26 Mar 2026, @bob wrote:\n> > older\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "",
		},
		{
			name:     "only quote with fractale footer yields empty",
			input:    "Le jeu. 10 déc. 2026 à 13:55, Alice <notifications@example.com> a écrit :\n> Message original\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.",
			expected: "",
		},
		{
			name:     "signature at end",
			input:    "Hello, this is my reply.\n\n--\nJohn Doe\ntel: 02020",
			expected: "Hello, this is my reply.",
		},
		{
			name:     "signature at end with trailing blank lines",
			input:    "Hello, this is my reply.\n\n--\nJohn Doe\ntel: 02020\n\n",
			expected: "Hello, this is my reply.",
		},
		{
			name:     "signature without preceding blank line not stripped",
			input:    "Hello, this is my reply.\n--\nJohn Doe",
			expected: "Hello, this is my reply.\n--\nJohn Doe",
		},
		{
			name:     "bare -- with no content after not stripped",
			input:    "Hello, this is my reply.\n\n--\n\n",
			expected: "Hello, this is my reply.\n\n--\n\n",
		},
		{
			name:     "signature after quote stripped",
			input:    "My reply.\n\n--\nJohn Doe\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> quoted\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "My reply.",
		},
		{
			name:     "only signature yields empty",
			input:    "\n--\nJohn Doe",
			expected: "",
		},
		{
			name:     "only signature above quote yields empty",
			input:    "\n-- \nJohn Doe\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> quoted\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "",
		},
		{
			name:     "text after signature block not stripped",
			input:    "Hello.\n\n--\nJohn Doe\n\nSome extra text here.",
			expected: "Hello.\n\n--\nJohn Doe\n\nSome extra text here.",
		},
		{
			name:     "text between signature and quote not stripped",
			input:    "Reply.\n\n--\nJohn Doe\n\nPS: forgot to mention this.\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> quoted\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Reply.\n\n--\nJohn Doe\n\nPS: forgot to mention this.",
		},
		{
			name:     "signature after quote both stripped",
			input:    "My reply.\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> quoted\n> —\n> You are receiving this because you are subscribed to this tension.\n\n--\nJohn Doe\ntel: 02020",
			expected: "My reply.",
		},
		{
			name:     "signature before quote both stripped",
			input:    "My reply.\n\n--\nJohn Doe\ntel: 02020\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> quoted\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "My reply.",
		},
		{
			name:     "text between signature and EOF not stripped",
			input:    "Reply.\n\n--\nJohn Doe\n\nActually one more thing.",
			expected: "Reply.\n\n--\nJohn Doe\n\nActually one more thing.",
		},
		{
			name:     "signature delimiter with trailing space (RFC 3676)",
			input:    "Hello.\n\n-- \nJohn Doe\ntel: 02020",
			expected: "Hello.",
		},
		{
			name:     "quote at start and signature at end",
			input:    "On Mon, 27 Mar 2026, @alice wrote:\n> quoted\n> —\n> You are receiving this because you are subscribed to this tension.\n\nMy reply.\n\n--\nJohn Doe",
			expected: "My reply.",
		},
		{
			name:     "two -- blocks only last one is signature",
			input:    "First part.\n\n--\nSeparator text\n\nSecond part.\n\n--\nJohn Doe",
			expected: "First part.\n\n--\nSeparator text\n\nSecond part.",
		},
		{
			// A quote is only cut with our footer in it: a header alone proves nothing.
			name:     "quote under a header without our footer kept",
			input:    "My reply.\n\nOn Mon, 27 Mar 2026 at 10:00, Alice (@alice) <notifications@example.com> wrote:\n> Original message",
			expected: "My reply.\n\nOn Mon, 27 Mar 2026 at 10:00, Alice (@alice) <notifications@example.com> wrote:\n> Original message",
		},
		{
			name:     "sentence shaped like a header naming a user kept",
			input:    "Hi,\n\nOn this point @alice wrote something similar:\n\nwe should wait.",
			expected: "Hi,\n\nOn this point @alice wrote something similar:\n\nwe should wait.",
		},
		{
			name:     "outlook divider without our footer kept",
			input:    "FYI.\n\n-----Original Message-----\nFrom: Carol <carol@example.com>\nSubject: Invoice\n\nPlease find the invoice.",
			expected: "FYI.\n\n-----Original Message-----\nFrom: Carol <carol@example.com>\nSubject: Invoice\n\nPlease find the invoice.",
		},
		{
			name:     "sentence shaped like a header above a quoted notification kept",
			input:    "Le rapport que Marie a écrit est disponible ici :\nhttps://example.com/doc\n\nLe lun. 27 mars 2026 à 10:00, Alice <notifications@example.com> a écrit :\n> Message original\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Le rapport que Marie a écrit est disponible ici :\nhttps://example.com/doc",
		},
		{
			// A header starts its line: after reply text it is not one. Plain-text only shape (or one text run):
			// from HTML a header block has its own line, see the "unmarked reply ..." cases of TestStripEmailHTML.
			name:     "header after reply text on the same line kept",
			input:    "Yes, it's fine. Le jeu. 23 avr. 2026 à 05:49, Alice D. <notifications@example.com> a écrit :\n> Hi @bob.doe, message content.",
			expected: "Yes, it's fine. Le jeu. 23 avr. 2026 à 05:49, Alice D. <notifications@example.com> a écrit :\n> Hi @bob.doe, message content.",
		},
		{
			// A header names the author of a notification, by @username or by our address.
			name:     "header naming nobody of ours kept",
			input:    "My reply.\n\nOn Mon, 27 Mar 2026 at 10:00, Carol <carol@example.com> wrote:\n> Hi, message content.",
			expected: "My reply.\n\nOn Mon, 27 Mar 2026 at 10:00, Carol <carol@example.com> wrote:\n> Hi, message content.",
		},
		{
			name:     "sentence shaped like a header kept",
			input:    "Bonjour,\n\nLe rapport que Marie a écrit est disponible ici :\n\nhttps://example.com/doc\n\nBased on what you wrote, here are my points:\n\n- point 1",
			expected: "Bonjour,\n\nLe rapport que Marie a écrit est disponible ici :\n\nhttps://example.com/doc\n\nBased on what you wrote, here are my points:\n\n- point 1",
		},
		{
			name:     "sentence shaped like a wrapped header kept",
			input:    "Bonjour,\n\nLe projet avance bien, voici ce que Paul\na écrit hier :\n\nson texte",
			expected: "Bonjour,\n\nLe projet avance bien, voici ce que Paul\na écrit hier :\n\nson texte",
		},
		{
			// Not the first half of a wrapped header: the next line is a header by itself.
			name:     "reply line starting like a header directly above the header kept",
			input:    "Le fichier est prêt\nLe lun. 27 mars 2026 à 10:00, Alice <notifications@example.com> a écrit :\n> Message original\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Le fichier est prêt",
		},
		{
			// NOTE(gotcha): the line holding our address is cut whole, the reply text before the header included.
			// Plain-text only shape, see "unmarked reply above header and quoted notification" in TestStripEmailHTML.
			name:     "header with our address after reply text above fractale footer cut with its line",
			input:    "Yes, it's fine. Le jeu. 23 avr. 2026 à 05:49, Alice D. <notifications@example.com> a écrit :\n> Hi @bob.doe, message content.\n> —\n> You are receiving this because you have been mentionned.\n> View it on Fractale or reply to this email directly.",
			expected: "",
		},
		{
			name:     "fractale footer strips quoted block without > prefix",
			input:    "My reply.\nLe jeu. 23 avr. 2026 à 05:49, Alice D. <notifications@example.com> a écrit :\n\nHi @bob.doe, message content.\n—\nYou are receiving this because you have been mentionned.\nView it on Fractale or reply to this email directly.",
			expected: "My reply.",
		},
		{
			name:     "fractale footer alone without quote header",
			input:    "My reply.\n—\nYou are receiving this because you have been mentionned.\nView it on Fractale or reply to this email directly.",
			expected: "My reply.",
		},
		{
			// Only EN, FR, DE, ES and IT headers are known: without our footer below there is no anchor.
			name:     "header in another language without fractale footer kept",
			input:    "Mijn antwoord.\n\nOp do 10 dec. 2026 om 13:55 schreef Alice <notifications@example.com>:\n> Origineel bericht\n> tweede regel",
			expected: "Mijn antwoord.\n\nOp do 10 dec. 2026 om 13:55 schreef Alice <notifications@example.com>:\n> Origineel bericht\n> tweede regel",
		},
		{
			name:     "header in another language cut at our address above fractale footer",
			input:    "Mijn antwoord.\n\nOp do 10 dec. 2026 om 13:55 schreef Alice <notifications@example.com>:\n> Origineel bericht\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.",
			expected: "Mijn antwoord.",
		},
		{
			name:     "outlook reply to a notification cut at our address",
			input:    outlookReply,
			expected: "Sounds good to me.",
		},
		{
			name:     "outlook french reply to a notification cut at our address",
			input:    "Ça me va.\n\n________________________________\nDe : Alice <notifications@example.com>\nEnvoyé : jeudi 10 décembre 2026 13:55\nÀ : jane.doe@example.com\nObjet : [org] Budget\n\nQu'en penses-tu ?\n" + ourFooter,
			expected: "Ça me va.",
		},
		{
			// As converted from Outlook's HTML part: the "---" of the <hr> would turn the reply into a heading.
			name: "outlook markdown reply to a notification cut at our address",
			input: "Sounds good to me.\n---\n**From:** Alice <[notifications@example.com](mailto:notifications@example.com)>  \n" +
				"**Sent:** Thursday, December 10, 2026 1:55 PM  \n**To:** jane.doe@example.com <jane.doe@example.com>  \n**Subject:** [org] Budget\u00a0\n" +
				"What do you think?\n—You are receiving this because you are subscribed to this tension.  \n" +
				"[View it on Fractale](https://example.com/tension/org/0x1?eid=0x2) or reply to this email directly.",
			expected: "Sounds good to me.",
		},
		{
			name:     "nothing above our address yields empty",
			input:    "________________________________\nFrom: Alice <Notifications@Example.com>\nSubject: [org] Budget\n\nWhat do you think?\n" + ourFooter,
			expected: "",
		},
		{
			name:     "fractale footer without header nor our address drops the footer only",
			input:    "My reply.\n\nFrom: Alice <alice@example.com>\nSubject: [org] Budget\n\nWhat do you think?\n" + ourFooter,
			expected: "My reply.\n\nFrom: Alice <alice@example.com>\nSubject: [org] Budget\n\nWhat do you think?",
		},
		{
			name:     "our address without fractale footer kept",
			input:    "Mails from notifications@example.com land in my spam folder.\n\nCan you check?",
			expected: "Mails from notifications@example.com land in my spam folder.\n\nCan you check?",
		},
		{
			name:     "tagged notifier address above fractale footer cut",
			input:    "Sounds good to me.\n\n________________________________\nFrom: Alice <notifications+t0x1@example.com>\nSubject: [org] Budget\n\nWhat do you think?\n" + ourFooter,
			expected: "Sounds good to me.",
		},
		{
			name:     "tagged notifier address mixed case above fractale footer cut",
			input:    "Sounds good to me.\n\nFrom: Alice <Notifications+C0xABC@Example.com>\nSubject: [org] Budget\n\nWhat do you think?\n" + ourFooter,
			expected: "Sounds good to me.",
		},
		{
			name:     "tagged notifier address with delimiter before domain not matched",
			input:    "My reply.\n\nFrom: notifications+info and bob@example.com\nSubject: [org] Budget\n\nWhat do you think?\n" + ourFooter,
			expected: "My reply.\n\nFrom: notifications+info and bob@example.com\nSubject: [org] Budget\n\nWhat do you think?",
		},
		{
			name:     "empty tag notifier address not matched",
			input:    "My reply.\n\nFrom: Alice <notifications+@example.com>\nSubject: [org] Budget\n\nWhat do you think?\n" + ourFooter,
			expected: "My reply.\n\nFrom: Alice <notifications+@example.com>\nSubject: [org] Budget\n\nWhat do you think?",
		},
		{
			name:     "second tagged notifier occurrence on line matched",
			input:    "My reply.\n\nNote notifications+info, sender <notifications+t0x1@example.com>\n\nWhat do you think?\n" + ourFooter,
			expected: "My reply.",
		},
		{
			name:     "quote header directly after reply without blank line",
			input:    "My reply.\nOn Mon, 27 Mar 2026, @alice <alice@example.com> wrote:\n> quoted line\n> second line\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "My reply.",
		},
		{
			name:     "unquoted quote block after header stripped",
			input:    "My reply.\nOn Mon, 27 Mar 2026, @alice <alice@example.com> wrote:\nquoted line\nsecond quoted\n—\nYou are receiving this because you are subscribed to this tension.",
			expected: "My reply.",
		},
		{
			name:     "unquoted quote block after header and blank line stripped",
			input:    "My reply.\n\nOn Mon, 27 Mar 2026, @alice <alice@example.com> wrote:\n\nquoted line\n—\nYou are receiving this because you are subscribed to this tension.",
			expected: "My reply.",
		},
		{
			name:     "unmarked text below quoted lines kept (bottom-post)",
			input:    "Before.\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> quoted\n\nAfter this line.",
			expected: "Before.\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> quoted\n\nAfter this line.",
		},
		{
			name:     "outlook original message divider",
			input:    "My reply.\n\n-----Original Message-----\nFrom: Alice <alice@example.com>\nSent: Monday, March 27, 2026\nSubject: Re: something\n\nOriginal text here.\n—\nYou are receiving this because you are subscribed to this tension.",
			expected: "My reply.",
		},
		{
			name:     "outlook french message d'origine divider",
			input:    "Ma réponse.\n\n-----Message d'origine-----\nDe : Alice\nEnvoyé : lundi 27 mars 2026\n\nTexte original.\n—\nYou are receiving this because you are subscribed to this tension.",
			expected: "Ma réponse.",
		},
		{
			name:     "outlook german ursprungliche nachricht divider",
			input:    "Meine Antwort.\n\n-----Ursprüngliche Nachricht-----\nVon: Alice\nGesendet: Montag, 27. März 2026\n\nOriginaltext.\n—\nYou are receiving this because you are subscribed to this tension.",
			expected: "Meine Antwort.",
		},
		{
			name:     "outlook spanish mensaje original divider",
			input:    "Mi respuesta.\n\n-----Mensaje original-----\nDe: Alice\nEnviado: lunes, 27 de marzo de 2026\n\nTexto original.\n—\nYou are receiving this because you are subscribed to this tension.",
			expected: "Mi respuesta.",
		},
		{
			name:     "outlook italian messaggio originale divider",
			input:    "La mia risposta.\n\n-----Messaggio originale-----\nDa: Alice\nInviato: lunedì 27 marzo 2026\n\nTesto originale.\n—\nYou are receiving this because you are subscribed to this tension.",
			expected: "La mia risposta.",
		},
		{
			name:     "only View it on Fractale anchor (first line stripped)",
			input:    "My reply.\n> [View it on Fractale](https://fractale.co/tension/x/y), reply to this email directly.",
			expected: "My reply.",
		},
		{
			name:     "french header with no-break spaces and fractale footer",
			input:    "Voici ma réponse.\n\nLe\u00a0jeu. 10 déc. 2026 à 13:55, Alice <notifications@example.com> a écrit\u00a0:\n> Message original\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.",
			expected: "Voici ma réponse.",
		},
		{
			name:     "french header with narrow no-break spaces",
			input:    "Voici ma réponse.\n\nLe\u202fjeu. 10 déc. 2026 à 13:55, Alice <notifications@example.com> a\u202fécrit\u202f:\n> Message original\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Voici ma réponse.",
		},
		{
			name:     "no-break space before quote header at start",
			input:    "\u00a0Le\u00a0jeu. 10 déc. 2026 à 13:55, Alice <notifications@example.com> a écrit\u00a0:\n> Message original\n> —\n> You are receiving this because you are subscribed to this tension.\n\nVoici ma réponse.",
			expected: "Voici ma réponse.",
		},
		{
			name:     "no-break spaces in the reply are kept",
			input:    "Très bien\u00a0! À 10\u202fh.\n\nLe\u00a0jeu. 10 déc. 2026 à 13:55, Alice <notifications@example.com> a écrit\u00a0:\n> Message original\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "Très bien\u00a0! À 10\u202fh.",
		},
		{
			name:     "wrapped french header with fractale footer",
			input:    "Voici ma réponse.\n\nLe jeu. 10 déc. 2026 à 13:55, Alice <notifications@example.com> a\nécrit :\n\n> Message original\n>\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.",
			expected: "Voici ma réponse.",
		},
		{
			name:     "wrapped english header with fractale footer",
			input:    "My reply.\n\nOn Thu, Dec 10, 2026 at 1:55 PM Alice <notifications@example.com>\nwrote:\n\n> Original message\n>\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.",
			expected: "My reply.",
		},
		{
			name:     "wrapped header at start",
			input:    "On Thu, Dec 10, 2026 at 1:55 PM Alice <notifications@example.com>\nwrote:\n> Original message\n> —\n> You are receiving this because you are subscribed to this tension.\n\nMy reply.",
			expected: "My reply.",
		},
		{
			// The two-line form is only trusted when the header starts its own line.
			name:     "wrapped header after reply text on the same line not stripped",
			input:    "Fine by me. On Thu, Dec 10, 2026 at 1:55 PM Alice <notifications@example.com>\nwrote:\n> Original message",
			expected: "Fine by me. On Thu, Dec 10, 2026 at 1:55 PM Alice <notifications@example.com>\nwrote:\n> Original message",
		},
		{
			name:     "sender address signature dropped",
			input:    "Sounds good.\n\nJane Doe\ntel: 01 99 00 00 00\nJANE.DOE@example.com",
			from:     "jane.doe@example.com",
			expected: "Sounds good.",
		},
		{
			name:     "sender address signature as mailto link dropped",
			input:    "Sounds good.\n\nSecond paragraph.\n\n**Jane Doe**\n[jane.doe@example.com](mailto:jane.doe@example.com)\n",
			from:     "Jane.Doe@Example.com",
			expected: "Sounds good.\n\nSecond paragraph.",
		},
		{
			name:     "sender address signature above quote dropped",
			input:    "Sounds good.\n\nJane Doe\njane.doe@example.com\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> quoted\n> —\n> You are receiving this because you are subscribed to this tension.",
			from:     "jane.doe@example.com",
			expected: "Sounds good.",
		},
		{
			name:     "sender address in the only paragraph kept",
			input:    "Reach me at jane.doe@example.com\nif needed.",
			from:     "jane.doe@example.com",
			expected: "Reach me at jane.doe@example.com\nif needed.",
		},
		{
			name:     "sender address inside a longer one kept",
			input:    "Sounds good.\n\nAsk joann@example.com or ann@example.com.au for details.",
			from:     "ann@example.com",
			expected: "Sounds good.\n\nAsk joann@example.com or ann@example.com.au for details.",
		},
		{
			name:     "sender address signature ending a sentence dropped",
			input:    "Sounds good.\n\nJane Doe, <jane.doe@example.com>.",
			from:     "jane.doe@example.com",
			expected: "Sounds good.",
		},
		{
			// No signature found: the last paragraph may be one, its phone numbers are masked.
			name:     "phone numbers of the last paragraph masked",
			input:    "Call 01 99 00 00 00 today.\n\nJane Doe\ntel : 01 99 00 00 00\nmob: +33 (0)6 12 34 56 78",
			expected: "Call 01 99 00 00 00 today.\n\nJane Doe\ntel : ** ** ** ** 00\nmob: +** (*)* ** ** ** 78",
		},
		{
			name:     "phone number of the only paragraph masked",
			input:    "Ok.\nJane, 0199000000",
			expected: "Ok.\nJane, ********00",
		},
		{
			// Short numbers, mixed separators (dates, times), IP addresses, bare ids, card-long runs, file names, URLs and cid references are not phone numbers.
			name: "numbers other than phones in the last paragraph kept",
			input: "Ok.\n\nDue 2026-12-10, budget 1 500 000, see https://example.com/t/1765371340\n" +
				"Meeting 2026-12-10 13:55, or 10.12.2026 14h, from 2026-12-10 2026-12-11\n" +
				"Server 192.168.100.200, order 1765371340, card 4111 1111 1111 1111, mixed (555) 123-4567\n" +
				"![Screenshot_20261210-135540.png](cid:20261210-135540@example.com)",
			expected: "Ok.\n\nDue 2026-12-10, budget 1 500 000, see https://example.com/t/1765371340\n" +
				"Meeting 2026-12-10 13:55, or 10.12.2026 14h, from 2026-12-10 2026-12-11\n" +
				"Server 192.168.100.200, order 1765371340, card 4111 1111 1111 1111, mixed (555) 123-4567\n" +
				"![Screenshot_20261210-135540.png](cid:20261210-135540@example.com)",
		},
		{
			name:     "phone number forms masked",
			input:    "Ok.\n\n555-123-4567, 01.99.00.00.00, (555) 123 4567, +33199000000",
			expected: "Ok.\n\n***-***-**67, **.**.**.**.00, (***) *** **67, +*********00",
		},
		{
			name:     "phone number kept above a signature that was found",
			input:    "Call 01 99 00 00 00\n\n-- \nJane Doe",
			expected: "Call 01 99 00 00 00",
		},
		{
			name:     "other address in last paragraph kept",
			input:    "Sounds good.\n\nAsk bob@example.com for details.",
			from:     "jane.doe@example.com",
			expected: "Sounds good.\n\nAsk bob@example.com for details.",
		},
		{
			name:     "empty from keeps sender address paragraph",
			input:    "Sounds good.\n\nJane Doe\njane.doe@example.com",
			expected: "Sounds good.\n\nJane Doe\njane.doe@example.com",
		},
		{
			// Plain part of the captured Gmail reply whose HTML part is gmailReplyHTML.
			name: "gmail plain part: signature, wrapped header, fractale footer",
			input: "Sounds good to me\n\n\n*Jane DOE*\n*tel :* 01 99 00 00 00\n*@ :* jane.doe@example.com\n\n" +
				"Le jeu. 10 déc. 2026 à 13:55, Alice <notifications@example.com> a\nécrit :\n\n" +
				"> What do you think?\n>\n> —\n> You are receiving this because you have role in this circle.\n" +
				"> View it on Fractale\n> <https://example.com/tension/org/0x1?eid=0x2&goto=2026-12-10T12:55:40Z>\n" +
				"> or reply to this email directly.\n>\n",
			from:     "jane.doe@example.com",
			expected: "Sounds good to me",
		},
		{
			name:     "mail app footer above quote with fractale footer",
			input:    "Ok.\n\nEnvoyé de mon iPhone\n\nLe jeu. 10 déc. 2026 à 13:55, Alice <notifications@example.com> a écrit :\n> Message original\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.",
			expected: "Ok.",
		},
		{
			name:     "mail app footer below quote at start",
			input:    "On Mon, 27 Mar 2026, @alice wrote:\n> quoted\n> —\n> You are receiving this because you are subscribed to this tension.\n\nOk.\n\nSent from my iPhone\n",
			expected: "Ok.",
		},
		{
			name:     "mail app footer only yields empty",
			input:    "Sent from my iPhone\n",
			expected: "",
		},
		{
			name:     "mail app footer only above quote yields empty",
			input:    "Sent from my iPhone\n\nOn Mon, 27 Mar 2026, @alice wrote:\n> quoted\n> —\n> You are receiving this because you are subscribed to this tension.",
			expected: "",
		},
		{
			name:     "mail app footer below signature both stripped",
			input:    "Ok.\n\n-- \nJane Doe\n\nSent from my iPhone",
			expected: "Ok.",
		},
		{
			name:     "mail app footer below sender address signature both stripped",
			input:    "Ok.\n\nJane Doe\njane.doe@example.com\n\nSent from my iPhone",
			from:     "jane.doe@example.com",
			expected: "Ok.",
		},
		{
			name:     "mail app footer in the middle kept",
			input:    "Sent from my iPhone\n\nActual text below.",
			expected: "Sent from my iPhone\n\nActual text below.",
		},
		{
			name:     "bottom-posted reply under quoted notification with fractale footer",
			input:    "On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n> What do you think?\n>\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.\n\nSounds good to me.",
			expected: "Sounds good to me.",
		},
		{
			name:     "bottom-posted reply under wrapped header and quoted notification with fractale footer",
			input:    "On Thu, Dec 10, 2026 at 1:55 PM Alice <notifications@example.com>\nwrote:\n> What do you think?\n>\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.\n\nSounds good to me.",
			expected: "Sounds good to me.",
		},
		{
			name:     "quoted notification with fractale footer and no reply yields empty",
			input:    "On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n> What do you think?\n>\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.\n",
			expected: "",
		},
		{
			// No ">" markers: a reply below cannot be told from the quote, all is cut.
			name:     "unmarked notification with fractale footer at start yields empty",
			input:    "On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n\nWhat do you think?\n—\nYou are receiving this because you are subscribed to this tension.\nView it on Fractale or reply to this email directly.",
			expected: "",
		},
		{
			name:     "top-posted reply above quoted notification with fractale footer",
			input:    "Sounds good to me.\n\nOn Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n> What do you think?\n>\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.",
			expected: "Sounds good to me.",
		},
		{
			name:     "top-posted reply with signature below quoted notification both stripped",
			input:    "Sounds good to me.\n\nOn Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n> What do you think?\n>\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.\n\n-- \nJane Doe",
			expected: "Sounds good to me.",
		},
		{
			name: "interleaved reply to a notification kept",
			input: "On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n" +
				"> First question?\n\nYes.\n\n" +
				"> Second question?\n> —\n> You are receiving this because you are subscribed to this tension.\n" +
				"> View it on Fractale or reply to this email directly.\n\nNo.",
			expected: "On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n" +
				"> First question?\n\nYes.\n\n" +
				"> Second question?\n> —\n> You are receiving this because you are subscribed to this tension.\n" +
				"> View it on Fractale or reply to this email directly.\n\nNo.",
		},
		{
			name: "interleaved reply under unlisted-language header with our address kept",
			input: "Op do 10 dec. 2026 om 13:55 schreef Alice <notifications@example.com>:\n" +
				"> Eerste vraag?\n\nJa.\n\n" +
				"> Tweede vraag?\n> —\n> You are receiving this because you are subscribed to this tension.\n" +
				"> View it on Fractale or reply to this email directly.\n\nNee.",
			expected: "Op do 10 dec. 2026 om 13:55 schreef Alice <notifications@example.com>:\n" +
				"> Eerste vraag?\n\nJa.\n\n" +
				"> Tweede vraag?\n> —\n> You are receiving this because you are subscribed to this tension.\n" +
				"> View it on Fractale or reply to this email directly.\n\nNee.",
		},
		{
			name: "interleaved reply strips trailing -- signature",
			input: "On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n" +
				"> First question?\n\nYes.\n\n" +
				"> Second question?\n> —\n> You are receiving this because you are subscribed to this tension.\n" +
				"> View it on Fractale or reply to this email directly.\n\nNo.\n\n-- \nJane Doe\ntel: 01 99 00 00 00",
			expected: "On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n" +
				"> First question?\n\nYes.\n\n" +
				"> Second question?\n> —\n> You are receiving this because you are subscribed to this tension.\n" +
				"> View it on Fractale or reply to this email directly.\n\nNo.",
		},
		{
			name: "interleaved reply strips trailing mail app footer",
			input: "On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n" +
				"> First question?\n\nYes.\n\n" +
				"> Second question?\n> —\n> You are receiving this because you are subscribed to this tension.\n" +
				"> View it on Fractale or reply to this email directly.\n\nNo.\n\nSent from my iPhone",
			expected: "On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n" +
				"> First question?\n\nYes.\n\n" +
				"> Second question?\n> —\n> You are receiving this because you are subscribed to this tension.\n" +
				"> View it on Fractale or reply to this email directly.\n\nNo.",
		},
		{
			name: "interleaved reply strips trailing sender address signature",
			input: "On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n" +
				"> First question?\n\nYes.\n\n" +
				"> Second question?\n> —\n> You are receiving this because you are subscribed to this tension.\n" +
				"> View it on Fractale or reply to this email directly.\n\nNo.\n\nJane Doe\njane.doe@example.com",
			from: "jane.doe@example.com",
			expected: "On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n" +
				"> First question?\n\nYes.\n\n" +
				"> Second question?\n> —\n> You are receiving this because you are subscribed to this tension.\n" +
				"> View it on Fractale or reply to this email directly.\n\nNo.",
		},
		{
			name:     "interleaved reply under header without fractale footer kept",
			input:    "Intro.\n\nOn Thu, Dec 10, 2026 at 1:55 PM, @alice wrote:\n> First question?\n\nYes.\n\n> Second question?\n\nNo.",
			expected: "Intro.\n\nOn Thu, Dec 10, 2026 at 1:55 PM, @alice wrote:\n> First question?\n\nYes.\n\n> Second question?\n\nNo.",
		},
		{
			name:     "german bottom-post under quoted notification with our address",
			input:    "Am 10.12.2026 um 13:55 schrieb Alice <notifications@example.com>:\n> Was meinst du?\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.\n\nPasst mir gut.",
			expected: "Passt mir gut.",
		},
		{
			name:     "german bottom-post under quoted notification with username",
			input:    "Am 10.12.2026 um 13:55 schrieb Alice (@alice):\n> Was meinst du?\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.\n\nPasst mir gut.",
			expected: "Passt mir gut.",
		},
		{
			name:     "german bottom-post under quoted notification without author keeps header",
			input:    "Am 10.12.2026 um 13:55 schrieb Alice:\n> Was meinst du?\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.\n\nPasst mir gut.",
			expected: "Am 10.12.2026 um 13:55 schrieb Alice:\n\nPasst mir gut.",
		},
		{
			name:     "unlisted-language bottom-post with our address ending in colon",
			input:    "Op do 10 dec. 2026, Alice <notifications@example.com> schreef:\n> Wat denk je?\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.\n\nKlinkt goed.",
			expected: "Klinkt goed.",
		},
		{
			name:     "unlisted-language top-post without our address keeps header",
			input:    "Klinkt goed.\n\nOp do 10 dec. 2026, Alice schreef:\n> Wat denk je?\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.",
			expected: "Klinkt goed.\n\nOp do 10 dec. 2026, Alice schreef:",
		},
		{
			name:     "unlisted-language bottom-post without our address keeps header",
			input:    "Op do 10 dec. 2026, Alice schreef:\n> Wat denk je?\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.\n\nKlinkt goed.",
			expected: "Op do 10 dec. 2026, Alice schreef:\n\nKlinkt goed.",
		},
		{
			name:     "top-posted reply ending with colon directly above quoted notification kept",
			input:    "My answer:\n> What do you think?\n> —\n> You are receiving this because you are subscribed to this tension.\n> View it on Fractale or reply to this email directly.",
			expected: "My answer:",
		},
		{
			name:     "outlook unquoted reply containing nested quote header cut at our address",
			input:    "Sounds good to me.\n\n________________________________\n" + outlookBlock + "\n\nOn Monday, @bob wrote:\n> Previous point\n" + ourFooter,
			expected: "Sounds good to me.",
		},
		{
			// NOTE(gotcha): same as above for an unquoted notification. Plain-text only shape, see
			// "unmarked reply above header and unquoted notification" in TestStripEmailHTML.
			name:     "unquoted header with our address after reply text cut with its line",
			input:    "Yes, it's fine. On Thu, Dec 10, 2026 at 1:55 PM, Alice <notifications@example.com> wrote:\n\nWhat do you think?\n" + ourFooter,
			expected: "",
		},
	}

	// Mail-app footers, dropped when they are the last line.
	for _, footer := range []string{
		"Sent from my iPhone",
		"Sent from my Galaxy",
		"Sent from my Verizon, Samsung Galaxy smartphone",
		"Sent from my phone so excuse the typos, the real answer is below",
		"Envoyé de mon iPhone",
		"Envoyé depuis mon appareil Galaxy",
		"Envoyé de mon\u00a0iPhone",
		"Sent from Mail for Windows",
		"Sent from Outlook for iOS",
		"Sent from Yahoo Mail on Android",
		"Sent from Proton Mail for iOS",
		"Sent with Proton Mail secure email.",
		"Sent from iPhone",
		"Sent via Gmail",
		"Envoyé à partir d'Outlook pour Android",
		"Envoyé à partir de Outlook pour Android",
		"Envoyé à partir de Courrier pour Windows",
		"Envoyé depuis l'iPhone",
		"Envoyé depuis l’iPhone",
		"Get Outlook for iOS",
		"Get Outlook for Android",
		"Get Outlook for the whole team",
		"Télécharger Outlook pour iOS",
		"Téléchargez Outlook pour iOS",
		"Obtenir Outlook pour Android",
		"Get [Outlook for iOS](https://aka.example/x)",
		"Get Outlook for iOS<https://aka.example/x>",
		"Sent from [Proton Mail](https://example.com) for iOS",
		"*Sent from my iPhone*",
		"SENT FROM MY IPHONE",
	} {
		tests = append(tests, struct{ name, input, from, expected string }{
			name: "mail app footer: " + footer, input: "Ok.\n\n" + footer, expected: "Ok.",
		})
	}
	// Last lines that do not start with a known EN/FR mail-app footer prefix.
	for _, line := range []string{
		"Sent from the office.",
		"Sent from Mailbox",
		"Von meinem iPhone gesendet",
		"> Sent from my iPhone",
	} {
		tests = append(tests, struct{ name, input, from, expected string }{
			name: "not a mail app footer: " + line, input: "Ok.\n\n" + line, expected: "Ok.\n\n" + line,
		})
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := StripEmailQuote(tt.input, tt.from, notifier, false)
			if got != tt.expected {
				t.Errorf("StripEmailQuote():\n  got:  %q\n  want: %q", got, tt.expected)
			}
		})
	}

	// Without notifier the address anchor is off: only the footer block goes.
	t.Run("empty notifier keeps the outlook block", func(t *testing.T) {
		want := "Sounds good to me.\n\n________________________________\n" + outlookBlock
		if got := StripEmailQuote(outlookReply, "", "", false); got != want {
			t.Errorf("StripEmailQuote():\n  got:  %q\n  want: %q", got, want)
		}
	})

	// A signature removed upstream (StripEmailHTML): the last paragraph is the sender's text.
	t.Run("signed keeps the phone number", func(t *testing.T) {
		in := "Ok.\n\nCall me on 01 99 00 00 00"
		if got := StripEmailQuote(in, "", notifier, true); got != in {
			t.Errorf("StripEmailQuote():\n  got:  %q\n  want: %q", got, in)
		}
	})

	t.Run("domainless notifier matches tagged address", func(t *testing.T) {
		in := "Sounds good.\n\nFrom: Alice <notifications+t0x1@example.com>\n\nBody\n" + ourFooter
		if got := StripEmailQuote(in, "", "notifications@", false); got != "Sounds good." {
			t.Errorf("StripEmailQuote():\n  got:  %q\n  want: %q", got, "Sounds good.")
		}
		bad := "Sounds good.\n\nFrom: notifications+info and bob@example.com\n\nBody\n" + ourFooter
		wantBad := "Sounds good.\n\nFrom: notifications+info and bob@example.com\n\nBody"
		if got := StripEmailQuote(bad, "", "notifications@", false); got != wantBad {
			t.Errorf("StripEmailQuote():\n  got:  %q\n  want: %q", got, wantBad)
		}
	})
}
