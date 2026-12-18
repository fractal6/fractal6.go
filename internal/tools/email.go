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

package tools

import (
	"slices"
	"strings"
	"unicode"

	re "regexp"

	"golang.org/x/net/html"
)

// StripEmailHTML removes the signature and quoted-reply nodes of an inbound
// email from the mail client's own markup. It must run before HTMLToMarkdown,
// whose sanitizer drops the class/id attributes these markers live in; the
// output is not sanitized. Signatures are always removed (signed reports one
// was). Quotes are removed only for a plain top-posted reply: when content
// follows the quote (inline or bottom-posted reply, forward) they are left for
// StripEmailQuote to decide. A kept quote is made to start a paragraph, so the
// reply above it is separated from the quote header by a blank line.
// sigCIDs holds the cid tokens of the images embedded in the removed
// signatures (<img src="cid:token">), whose attachments are then useless.
//
// NOTE(gotcha): a forward the client wraps in a quote node with nothing below
// (Apple Mail's blockquote type=cite) is removed like a top-posted quote; accepted.
//
// NOTE(assume): only the Gmail and Thunderbird markers are backed by captured
// mails (see email_test.go); the Proton, Yahoo and Outlook ones come from
// knowledge of those clients' markup, confirm them with real samples.
func StripEmailHTML(s string) (out string, signed bool, sigCIDs []string, err error) {
	if s == "" {
		return "", false, nil, nil
	}
	doc, err := html.Parse(strings.NewReader(s))
	if err != nil {
		return "", false, nil, LogErr("StripEmailHTML", err)
	}

	// Signatures go first so one placed below the quote does not count as a reply.
	for _, n := range slices.Collect(doc.Descendants()) {
		if !isEmailSignature(n) {
			continue
		}
		signed = true
		for d := range n.Descendants() {
			if cid := imgCID(d); cid != "" && !slices.Contains(sigCIDs, cid) {
				sigCIDs = append(sigCIDs, cid)
			}
		}
		n.Parent.RemoveChild(n)
	}

	// Outermost quote nodes, and whether visible content follows the first one.
	var quotes []*html.Node
	replyBelow := false
	var walk func(n *html.Node)
	walk = func(n *html.Node) {
		if isEmailQuote(n) {
			quotes = append(quotes, n)
			return
		}
		if len(quotes) > 0 && isVisibleContent(n) {
			replyBelow = true
		}
		for c := n.FirstChild; c != nil; c = c.NextSibling {
			walk(c)
		}
	}
	walk(doc)
	for _, n := range quotes {
		if replyBelow {
			// An empty paragraph renders as a blank line: the reply above never shares a paragraph with a kept quote.
			n.Parent.InsertBefore(&html.Node{Type: html.ElementNode, Data: "p"}, n)
		} else {
			n.Parent.RemoveChild(n)
		}
	}

	// An image the kept content still shows is not the signature's alone.
	for n := range doc.Descendants() {
		if cid := imgCID(n); cid != "" {
			sigCIDs = slices.DeleteFunc(sigCIDs, func(c string) bool { return c == cid })
		}
	}

	var buf strings.Builder
	if err := html.Render(&buf, doc); err != nil {
		return "", false, nil, LogErr("StripEmailHTML", err)
	}
	return buf.String(), signed, sigCIDs, nil
}

// imgCID returns the token of an embedded image, <img src="cid:token">; "" for any other node.
func imgCID(n *html.Node) string {
	if n.Type != html.ElementNode || n.Data != "img" {
		return ""
	}
	cid, ok := strings.CutPrefix(getAttr(n, "src"), "cid:")
	if !ok {
		return ""
	}
	return cid
}

// isEmailSignature matches the signature container of Gmail, Thunderbird, Proton and Outlook.
func isEmailSignature(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	id := getAttr(n, "id")
	return hasClass(n, "gmail_signature", "gmail_signature_prefix", "moz-signature", "protonmail_signature_block") ||
		id == "Signature" || strings.HasPrefix(id, "ms-outlook-mobile-signature")
}

// isEmailQuote matches the quoted message and its "On ... wrote:" line (Gmail, Thunderbird, Apple Mail, Yahoo, Proton).
// NOTE(gotcha): Gmail's div.gmail_quote wrapper is not a quote, an inline reply sits inside it between split blockquotes.
// NOTE(debt): Outlook's quote (divRplyFwdMsg header followed by unwrapped siblings) is not handled.
func isEmailQuote(n *html.Node) bool {
	if n.Type != html.ElementNode {
		return false
	}
	if n.Data == "blockquote" && (hasClass(n, "gmail_quote") || getAttr(n, "type") == "cite") {
		return true
	}
	return hasClass(n, "gmail_attr", "moz-cite-prefix", "yahoo_quoted", "protonmail_quote")
}

// isVisibleContent: a non-blank text or an image, i.e. something the sender wrote.
func isVisibleContent(n *html.Node) bool {
	switch n.Type {
	case html.TextNode:
		return strings.TrimSpace(n.Data) != ""
	case html.ElementNode:
		return n.Data == "img"
	}
	return false
}

// hasClass reports whether n carries one of the class tokens (whole token, not substring).
func hasClass(n *html.Node, tokens ...string) bool {
	return slices.ContainsFunc(strings.Fields(getAttr(n, "class")), func(c string) bool {
		return slices.Contains(tokens, c)
	})
}

// reEmailQuoteHeader matches the quote headers of common clients in English,
// French, German, Spanish and Italian, looked for around our footer only;
// other languages and clients are left to the address anchor of
// stripFractaleFooter. The header must start its line
// (only ">" quoting before it) and end it with ":" (typical header
// terminator), with optional content between the keyword and the colon (e.g.
// the space of FR "a écrit :"). Group 1 is set for an "On ... wrote:" header,
// which isQuoteHeader accepts only with an author; not for Outlook's divider.
// Every \s is widened to Unicode space separators (U+00A0, U+202F...): Go's \s
// is ASCII-only and Gmail's French headers use no-break spaces.
var reEmailQuoteHeader = re.MustCompile(strings.ReplaceAll(`(?im)^(?:>|\s)*(?:((?:`+
	`On\s[^\n]{1,300}?wrote`+ // EN: "On Mon, 27 Mar 2026, Alice wrote:"
	`|Le\s[^\n]{1,300}?a\s+[eé]crit`+ // FR: "Le lun. ... a écrit :"
	`|Am\s[^\n]{1,300}?schrieb`+ // DE: "Am 27.03.2026 ... schrieb Alice:"
	`|El\s[^\n]{1,300}?escribi[oó]`+ // ES: "El lun, 27 mar 2026 ... escribió:"
	`|Il\s[^\n]{1,300}?ha\s+scritto`+ // IT: "Il lun 27 mar 2026 ... ha scritto:"
	`)[^\n]*:)`+
	// Outlook divider: "-----Original Message-----" and its FR/DE/ES/IT variants.
	`|-{2,}\s*(?:Original Message|Message d'origine|Urspr[uü]ngliche Nachricht|Mensaje original|Messaggio originale)\s*-{2,}`+
	`)\s*$`, `\s`, `[\s\p{Zs}]`))

// reAuthorRef matches the "@username" our notifications carry as sender name
// ("Alice (@alice)", see web/email/main.go); not the "@" inside an address.
var reAuthorRef = re.MustCompile(`(?:^|[^\w.+-])@[\w.-]+`)

// rePhone matches a phone-like run of digits and separators, or, first so that
// it is left intact, a URL or "cid:" reference; see maskPhones.
var rePhone = re.MustCompile(`(?i)(?:cid:|https?://)[^\s)>]+|\+?\(?\b\d[\d \t\p{Zs}().-]{6,}\d\b`)

// reIPv4 matches a run of rePhone that is an IP address.
var reIPv4 = re.MustCompile(`^\d{1,3}(?:\.\d{1,3}){3}$`)

// reEmailSignature matches the standard "-- " signature delimiter.
var reEmailSignature = re.MustCompile(`^--\s*$`)

// reFractaleFooter matches our own notification footer: stable anchors we
// control, reliable even when the surrounding quote structure is mangled.
// Either of the two footer lines is accepted — clients sometimes strip one.
var reFractaleFooter = re.MustCompile(`(?im)^\s*>?\s*(?:—\s*)?(?:You are receiving this because\b|\[?View it on Fractale\b)`)

// mailAppFooterRegexes matches the start of default EN/FR mail-app footers on
// the last non-blank line, leaving the rest of the line free. \s is widened as above.
// NOTE(assume): wordings come from knowledge of the apps' defaults, not from captured mails.
// NOTE(gotcha): any last line starting with one of these prefixes is dropped, even if the sender wrote more on that line.
var mailAppFooterRegexes = func() []*re.Regexp {
	patterns := []string{
		`^Sent\sfrom\smy\s.*$`,
		`^Envoy[eé]\s(?:de|depuis)\smon\s.*$`,
		`^Sent\s(?:from|with|via)\s(?:Mail|Outlook|Yahoo|Proton|Gmail|iPhone|iPad)\b.*$`,
		`^Envoy[eé]\s(?:de|depuis|avec|à\spartir\sde|à\spartir\sd['’])\s?(?:Mail|Courrier|Outlook|Yahoo|Proton|Gmail|l['’]iPhone|l['’]iPad)\b.*$`,
		`^(?:Get|T[eé]l[eé]charger|T[eé]l[eé]chargez|Obtenir)\sOutlook\s(?:for|pour)\s.*$`,
	}
	out := make([]*re.Regexp, len(patterns))
	for i, p := range patterns {
		out[i] = re.MustCompile(`(?i)` + strings.ReplaceAll(p, `\s`, `[\s\p{Zs}]`))
	}
	return out
}()

// reMarkdownLink matches "[text](url)" (group 1: text) and "<url>" autolinks.
var reMarkdownLink = re.MustCompile(`\[([^\]]*)\]\([^)]*\)|<https?://[^>\s]*>`)

// StripEmailQuote removes the quoted notification and trailing signature from
// an email body. A quote is only cut when it holds our notification footer:
// a quote header alone proves nothing, a sentence can be shaped like one and
// the quote of another mail is the sender's content. Signature can appear
// before or after the quoted block. from is
// the sender's bare address (may be empty), notifier the address our
// notifications are sent from (empty disables the address anchors). signed
// tells a signature was already removed from msg (StripEmailHTML). Without any
// signature found, the phone numbers of the last paragraph are masked: it may
// be a signature nothing marks. Returns "" when nothing but quote/signature is left.
func StripEmailQuote(msg, from, notifier string, signed bool) string {
	result := stripFractaleFooter(msg, notifier)
	dropSignature := func(strip func(string) string) {
		before := result
		result = strip(result)
		signed = signed || result != before
	}

	// Before the signature passes below, which only see a signature ending the message.
	result = stripMailAppFooter(result)
	dropSignature(stripTrailingSignature)
	dropSignature(func(s string) string { return stripSenderSignature(s, from) })

	if !signed {
		result = maskTrailingPhones(result)
	}
	return result
}

// isQuoteHeader: line is Outlook's divider, or an "On ... wrote:" header naming
// the author of one of our notifications, by "@username" or by our address.
// NOTE(gotcha): a header after reply text on its line, or naming nobody of ours
// (quote of a foreign mail, client printing the bare name), is not a header: it
// stays in the message, cheaper than cutting a sentence that looks like one.
// A header is only looked for around our footer, see stripFractaleFooter.
// The former is one text run or a plain-text part: HTMLToMarkdown gives a header block its own line.
func isQuoteHeader(line, notifier string) bool {
	m := reEmailQuoteHeader.FindStringSubmatch(line)
	return m != nil && (m[1] == "" || reAuthorRef.MatchString(line) || hasNotifierAddress(line, notifier))
}

// matchQuoteHeader returns the number of lines spanned by a quote header
// starting at lines[i]: 1, 2 when hard-wrapped onto the next line (plain-text
// parts), 0 when there is none.
func matchQuoteHeader(lines []string, i int, notifier string) int {
	if isQuoteHeader(lines[i], notifier) {
		return 1
	}
	// A line above a one-line header is reply text, not the first half of a wrapped one.
	if i+1 == len(lines) || isQuoteHeader(lines[i+1], notifier) {
		return 0
	}
	if isQuoteHeader(lines[i]+" "+lines[i+1], notifier) {
		return 2
	}
	return 0
}

func isQuoteOrBlank(line string) bool {
	t := strings.TrimSpace(line)
	return t == "" || strings.HasPrefix(t, ">")
}

// hasNotifierAddress reports whether line contains notifier ("<local>@<domain>")
// or its plus-addressed form ("<local>+<tag>@<domain>"), case-insensitively.
func hasNotifierAddress(line, notifier string) bool {
	if notifier == "" {
		return false
	}
	line = strings.ToLower(line)
	notifier = strings.ToLower(notifier)
	if strings.Contains(line, notifier) {
		return true
	}
	local, domain, ok := strings.Cut(notifier, "@")
	if !ok || local == "" {
		return false
	}
	prefix := local + "+"
	suffix := "@" + domain
	for s := line; ; {
		idx := strings.Index(s, prefix)
		if idx < 0 {
			return false
		}
		s = s[idx+len(prefix):]
		for i, r := range s {
			if r == '@' {
				if i > 0 && strings.HasPrefix(s[i:], suffix) {
					return true
				}
				break
			}
			if unicode.IsSpace(r) || strings.ContainsRune(`<>()[]"';,`, r) {
				break
			}
		}
	}
}

// stripFractaleFooter strips a quoted Fractale notification anchored by our
// footer line. Two modes, depending on whether the footer line is ">"-quoted:
//
//   - Quoted footer: removes the contiguous ">"/blank block holding the footer
//     and any header sitting directly above it (recognised 1- or 2-line header,
//     or a line holding our notifier address ending in ":"), keeping text both
//     above and below. If an unquoted reply line sits between an earlier quote
//     header/notifier and the footer's quoted block, the reply is interleaved:
//     msg is returned untouched, quotes included.
//   - Unquoted footer: scans above the footer for both the nearest recognised
//     header and the nearest line holding our notifier address, cutting at
//     whichever sits higher.
//     Falls back to dropping the footer block (and a preceding "—" line).
//
// NOTE(gotcha): a line holding our address is cut whole, reply text written before the header on that same line included.
// Such a line is one text run or comes from a plain-text part: HTMLToMarkdown gives a header block its own line.
// NOTE(assume): Outlook's "From: / Sent: / To: / Subject:" block shape comes from knowledge of the client, not from a captured mail.
// NOTE(gotcha): an unquoted header hard-wrapped with our address on its second line leaves its first line in the reply unless it also matches reEmailQuoteHeader.
func stripFractaleFooter(msg, notifier string) string {
	lines := strings.Split(msg, "\n")
	footerIdx := slices.IndexFunc(lines, reFractaleFooter.MatchString)
	if footerIdx < 0 {
		return msg
	}

	// Quoted footer: interleaved check, then remove the quoted block (+ direct header).
	// --
	if strings.HasPrefix(strings.TrimSpace(lines[footerIdx]), ">") {
		blockStart := footerIdx
		for blockStart > 0 && isQuoteOrBlank(lines[blockStart-1]) {
			blockStart--
		}
		blockEnd := footerIdx + 1
		for blockEnd < len(lines) && isQuoteOrBlank(lines[blockEnd]) {
			blockEnd++
		}

		var beforeLines []string
		hasDirectHeader := false
		if blockStart > 0 {
			above := blockStart - 1
			if above >= 1 && matchQuoteHeader(lines[:blockStart], above-1, notifier) == 2 {
				beforeLines = lines[:above-1]
				hasDirectHeader = true
			}
			if !hasDirectHeader && (isQuoteHeader(lines[above], notifier) ||
				hasNotifierAddress(lines[above], notifier) && strings.HasSuffix(strings.TrimSpace(lines[above]), ":")) {
				beforeLines = lines[:above]
				hasDirectHeader = true
			}
			if !hasDirectHeader {
				for i := range above {
					if matchQuoteHeader(lines[:above], i, notifier) > 0 || hasNotifierAddress(lines[i], notifier) {
						return msg
					}
				}
				beforeLines = lines[:blockStart]
			}
		}

		before := strings.TrimSpace(strings.Join(beforeLines, "\n"))
		after := strings.TrimSpace(strings.Join(lines[blockEnd:], "\n"))
		switch {
		case before != "" && after != "":
			return before + "\n\n" + after
		case before != "":
			return before
		default:
			return after
		}
	}

	// Unquoted footer: cut at the higher of the nearest recognised header and our address.
	// --
	preLines := lines[:footerIdx]
	headerIdx := -1
	for i := len(preLines) - 1; i >= 0; i-- {
		if matchQuoteHeader(preLines, i, notifier) > 0 {
			headerIdx = i
			break
		}
	}
	addrIdx := -1
	for i := len(preLines) - 1; i >= 0 && notifier != ""; i-- {
		if hasNotifierAddress(preLines[i], notifier) {
			addrIdx = i
			break
		}
	}

	if addrIdx >= 0 && (headerIdx < 0 || addrIdx < headerIdx) {
		kept := preLines[:addrIdx]
		isRule := func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("-_*=—", r) }
		for len(kept) > 0 && strings.TrimFunc(kept[len(kept)-1], isRule) == "" {
			kept = kept[:len(kept)-1]
		}
		return strings.TrimSpace(strings.Join(kept, "\n"))
	}
	if headerIdx >= 0 {
		return strings.TrimSpace(strings.Join(preLines[:headerIdx], "\n"))
	}

	// Neither header nor address: drop the footer block (and a preceding "—" line if any).
	for len(preLines) > 0 && strings.TrimSpace(preLines[len(preLines)-1]) == "" {
		preLines = preLines[:len(preLines)-1]
	}
	if n := len(preLines); n > 0 {
		last := strings.TrimSpace(strings.TrimLeft(preLines[n-1], "> \t"))
		if last == "—" {
			preLines = preLines[:n-1]
		}
	}
	return strings.TrimSpace(strings.Join(preLines, "\n"))
}

// stripMailAppFooter drops the last non-blank line when it starts with a known
// mail-app footer prefix ("Sent from my ...", "Get Outlook for ...").
// NOTE(gotcha): any last line starting with one of these prefixes is dropped.
func stripMailAppFooter(msg string) string {
	body := strings.TrimRightFunc(msg, unicode.IsSpace)
	nl := strings.LastIndexByte(body, '\n')
	// From the HTML part the footer is markdown: match its text, without link targets and emphasis.
	line := reMarkdownLink.ReplaceAllString(body[nl+1:], "$1")
	line = strings.TrimSpace(strings.NewReplacer("*", "", "_", "").Replace(line))
	if !slices.ContainsFunc(mailAppFooterRegexes, func(r *re.Regexp) bool { return r.MatchString(line) }) {
		return msg
	}
	return strings.TrimSpace(body[:nl+1])
}

// splitLastParagraph cuts msg just below its last blank line: last is the
// final paragraph, head the trimmed text above it ("" for a single paragraph).
func splitLastParagraph(msg string) (head, last string) {
	lines := strings.Split(strings.TrimSpace(msg), "\n")
	start := len(lines)
	for start > 0 && strings.TrimSpace(lines[start-1]) != "" {
		start--
	}
	return strings.TrimSpace(strings.Join(lines[:start], "\n")), strings.Join(lines[start:], "\n")
}

// stripSenderSignature drops the last paragraph when it holds the sender's
// address: a signature without "-- " delimiter or HTML markup can only be
// recognised by content, and the author's own address is the one
// high-precision signal. The address must match whole, not as a part of a
// longer one. The first paragraph is never dropped.
// NOTE(gotcha): a reply whose last paragraph intentionally quotes the author's own address loses that paragraph.
func stripSenderSignature(msg, from string) string {
	head, last := splitLastParagraph(msg)
	if from == "" || head == "" {
		return msg
	}
	words := strings.FieldsFunc(last, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("@._%+-", r)
	})
	isSender := func(w string) bool { return strings.EqualFold(strings.Trim(w, "."), from) }
	if !slices.ContainsFunc(words, isSender) {
		return msg
	}
	return head
}

// maskTrailingPhones masks the phone numbers of the last paragraph, which may
// be a signature nothing else gives away: the message is published and
// re-emailed to every subscriber.
func maskTrailingPhones(msg string) string {
	head, last := splitLastParagraph(msg)
	masked := maskPhones(last)
	if masked == last {
		return msg
	}
	if head == "" {
		return masked
	}
	return head + "\n\n" + masked
}

// maskPhones replaces by "*" all but the last two digits of each phone number:
// a run of 9 to 15 digits (E.164 maximum) written like one, with a "+", a
// leading 0 or one kind of separator among space, dot and dash. Mixing them is
// the mark of something else ("2026-03-27 10" of a date-time); IP addresses
// are left alone too.
// NOTE(gotcha): tuned against masking too much: a number written bare without a leading 0 ("612345678") or with mixed separators ("(555) 123-4567") is not masked, a reference written with one separator ("2026-000123456") is.
func maskPhones(s string) string {
	return rePhone.ReplaceAllStringFunc(s, func(m string) string {
		isDigit := func(r rune) bool { return r >= '0' && r <= '9' }
		left := 0
		for _, r := range m {
			if isDigit(r) {
				left++
			}
		}
		separators := 0
		for _, has := range []bool{strings.Contains(m, "."), strings.Contains(m, "-"), strings.ContainsFunc(m, unicode.IsSpace)} {
			if has {
				separators++
			}
		}
		// A ":" comes with a URL or a cid; bare digits without a leading 0 are an id, not a phone.
		bare := left == len(m) && m[0] != '0'
		if left < 9 || left > 15 || bare || separators > 1 || strings.Contains(m, ":") || reIPv4.MatchString(m) {
			return m
		}
		return strings.Map(func(r rune) rune {
			if !isDigit(r) {
				return r
			}
			left--
			if left < 2 {
				return r
			}
			return '*'
		}, m)
	})
}

// stripTrailingSignature strips the last "-- " delimited signature block at
// EOF (preceded by a blank line or first line of the message, followed by
// non-empty body then only blanks).
func stripTrailingSignature(msg string) string {
	lines := strings.Split(msg, "\n")
	// Scan backwards for the last signature delimiter.
	for i := len(lines) - 1; i >= 0; i-- {
		if !reEmailSignature.MatchString(lines[i]) {
			continue
		}
		// Must be preceded by at least one empty line, unless the message is
		// only the signature (what is left once the quote below it is cut).
		if i > 0 && strings.TrimSpace(lines[i-1]) != "" {
			continue
		}
		// Signature body: contiguous non-empty lines, then only blanks to EOF.
		j := i + 1
		for j < len(lines) && strings.TrimSpace(lines[j]) != "" {
			j++
		}
		if j == i+1 {
			// No content right after "--": not a signature.
			break
		}
		// Everything from j onward must be blank.
		trailingOk := true
		for _, l := range lines[j:] {
			if strings.TrimSpace(l) != "" {
				trailingOk = false
				break
			}
		}
		if !trailingOk {
			break
		}
		return strings.TrimSpace(strings.Join(lines[:i], "\n"))
	}
	return msg
}
