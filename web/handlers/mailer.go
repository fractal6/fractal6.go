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

package handlers

import (
	"bytes"
	"context"
	"encoding/base64"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/mail"
	"strings"

	"github.com/spf13/viper"

	"fractale/fractal6.go/db"
	"fractale/fractal6.go/graph"
	"fractale/fractal6.go/graph/codec"
	"fractale/fractal6.go/graph/model"
	"fractale/fractal6.go/internal/storage"
	. "fractale/fractal6.go/internal/tools"
)

/*
 *
 * This code manage receiving email as HTTP requests from the MTA
 *
 */

var (
	postalWebhookPK  string
	matrixPostalRoom string
	matrixToken      string
	serverDomain     string
)

func init() {
	postalWebhookPK = viper.GetString("mailer.dkim_key")
	matrixPostalRoom = viper.GetString("mailer.matrix_postal_room")
	matrixToken = viper.GetString("mailer.matrix_token")
	serverDomain = viper.GetString("server.domain")
}

type EmailForm struct {
	From               string              `json:"mail_from"`
	To                 string              `json:"rcpt_to"`
	Title              string              `json:"subject"`
	Msg                string              `json:"plain_body"`
	HtmlMsg            string              `json:"html_body"`
	References         string              `json:"references"`
	AutoSubmitted      string              `json:"auto_submitted"`
	AttachmentQuantity int                 `json:"attachment_quantity"`
	Attachments        []InboundAttachment `json:"attachments"`
}

// InboundAttachment is the shape Postal ships in the webhook payload. See
// postalserver/postal app/senders/http_sender.rb — there's no Content-ID or
// Content-Disposition, so cid-to-attachment matching is best-effort
// (filename heuristic + document-order). See web/handlers/cid.go.
type InboundAttachment struct {
	Filename    string `json:"filename"`
	ContentType string `json:"content_type"`
	Size        int    `json:"size"`
	Data        string `json:"data"` // base64
}

// parseReplyTarget extracts the tension or contract uid an inbound reply
// points at. Our outbound mails carry it twice (see web/email/main.go): in the
// Reply-To tag (`notifications+t{uid}@` / `+c{uid}@`), read back from rcpt_to,
// and in References (`<tension/{uid}@domain>` / `<contract/{uid}@domain>`).
// The tag wins: some MUAs (e.g. Samsung Email) drop References and only set
// In-Reply-To to Postal's own Message-ID. References remains the fallback for
// mails sent before the tag existed.
// Exactly one of (tid, contractid) is returned; both empty means no match.
//
// Both sources are sender-controlled, so ids are validated as well-formed uids
// here — they end up in DQL uid() roots downstream (getTensionHook,
// getContractHook, addTensionComment, addContractComment).
func parseReplyTarget(rcptTo, references string) (tid string, contractid string, err error) {
	local, _, _ := strings.Cut(rcptTo, "@")
	_, tag, _ := strings.Cut(local, "+")
	if rest, ok := strings.CutPrefix(tag, "t"); ok {
		tid = rest
	} else if rest, ok := strings.CutPrefix(tag, "c"); ok {
		contractid = rest
	}
	for _, r := range strings.Split(references, " ") {
		if tid != "" || contractid != "" {
			break
		}
		l := strings.TrimPrefix(r, "<")
		at := strings.Index(l, "@")
		if at < 0 {
			continue
		}
		if strings.HasPrefix(l, "tension/") {
			tid = l[len("tension/"):at]
			break
		}
		if strings.HasPrefix(l, "contract/") {
			contractid = l[len("contract/"):at]
			break
		}
	}
	if (tid != "" && db.ValidateUids(tid) != nil) ||
		(contractid != "" && db.ValidateUids(contractid) != nil) {
		return "", "", fmt.Errorf("Unknown references")
	}
	return tid, contractid, nil
}

// inboundBody returns the message as markdown reduced to what the sender
// wrote; "" when nothing else is left. Steps 1-3 run on html_body when there
// is one, else step 3 alone on plain_body; step 4 belongs to the handlers.
// sigCIDs are the cid tokens of the images of the signature step 1 removed.
//
// What is filtered out of a received email, in pipeline order:
//
//	Removed                         | Recognised by                                              | Where
//	-- 1. html_body, raw
//	signature                       | client class/id: Gmail, Thunderbird, Proton, Outlook       | StripEmailHTML
//	quoted message and its          | client class or blockquote type=cite: Gmail, Thunderbird,  | StripEmailHTML
//	"On ... wrote:" line            | Apple Mail, Yahoo, Proton; only when no text or image      |
//	                                | follows the quote (top-posted reply)                       |
//	-- 2. HTML -> markdown
//	unsafe or unknown HTML          | allowlist: other tags (text kept, script/style content     | HTMLToMarkdown (mdSanitizer)
//	                                | dropped), comments, attributes except href, src, alt       |
//	(nothing: lines kept apart)     | a div is on its own line, a blockquote has a blank line    | HTMLToMarkdown (renderNode),
//	                                | around it and a quote kept by step 1 starts a paragraph: a | StripEmailHTML
//	                                | reply never shares a line with a quote header or quoted    |
//	                                | text, which step 3 reads line by line                      |
//	-- 3. markdown, or plain_body when there is no html_body
//	Fractale notification footer    | line "You are receiving this because" or "View it on       | stripFractaleFooter
//	and the quote around it         | Fractale": a quote is only cut with it, a header alone     |
//	                                | proves nothing. If ">"-quoted: drop the contiguous ">"/    |
//	                                | blank block holding it plus a header directly above (known |
//	                                | header, or notifications[+<tag>]@<server.domain> ending    |
//	                                | with ":"), keeping text above and below; if an unquoted    |
//	                                | line sits between an earlier header/address and that block |
//	                                | (interleaved reply), keep quotes as-is and run signature   |
//	                                | passes only. If unquoted: cut at the higher of the nearest |
//	                                | recognised header or notifications[+<tag>]@<server.domain> |
//	                                | line (dropping trailing separator lines if cutting at the  |
//	                                | address); else drop the footer (and preceding "—") only    |
//	(the header looked for above)   | "On ... wrote:" in EN, FR, DE, ES, IT (also wrapped on two | isQuoteHeader
//	                                | lines): starts its line, ends it with ":" and names the    |
//	                                | author by "@username" or notifications[+<tag>]@<domain>;   |
//	                                | or Outlook's "---Original Message---" divider in those 5   |
//	                                | languages                                                  |
//	"-- " signature                 | "--" line after a blank line, then one block ending the    | stripTrailingSignature
//	                                | message                                                    |
//	mail-app footer                 | last non-blank line starting with an EN/FR mail-app prefix | stripMailAppFooter
//	                                | ("Sent from my ...", "Get Outlook for ..."), no tail bound |
//	signature without delimiter     | last paragraph holding the sender's address (mail_from) as | stripSenderSignature
//	                                | a whole address, unless it is the only paragraph           |
//	phone numbers (masked: all but  | runs of 9 to 15 digits and phone separators in the last    | maskTrailingPhones
//	the last two digits become "*") | paragraph, written with a "+", a leading 0 or one kind of  |
//	                                | separator among space, dot and dash (never mixed); not     |
//	                                | URLs, "cid:", IP addresses; only when no signature was     |
//	                                | found by any rule above (step 1 included)                  |
//	-- 4. handlers
//	the whole mail                  | automatic one (out of office, auto-generated): header      | decodeInboundEmail
//	                                | Auto-Submitted set and not "no"; ignored with a 200 before |
//	                                | step 1                                                     |
//	signature images                | attachment of an image the removed signature embedded,     | dropSignatureAttachments (cid.go)
//	                                | when exactly one filename matches its cid (whole token,    |
//	                                | part before "@", or that part plus an extension)           |
//	the whole reply                 | nothing left and no attachment: refused with a 400         | Notifications
//	                                | (Mailing still creates the tension from the subject)       |
//	other attachments               | already on the tension (same filename and size: a quoted   | processInboundAttachments
//	                                | image re-attached); beyond the count cap; over the         |
//	                                | per-file size cap; bad base64; all when storage is off     |
//	"![](cid:...)" image references | no attachment left to pair with                            | resolveCIDs (cid.go)
//
// Not filtered (known gaps):
//   - Any quote without the Fractale footer in it, header and ">" lines
//     included: quote of a mail that is not one of our notifications, forward,
//     footer trimmed by the client or the sender, footer quoted two levels deep
//     ("> > You are ..."). Step 1 aside, which goes by client markup alone.
//   - Around the footer, Outlook's quote (a "From: / Sent: / To: / Subject:"
//     block without the "Original Message" divider) and quote headers in
//     languages other than EN, FR, DE, ES, IT, when they do not print our
//     address. For a ">"-quoted notification with such a header, the quoted
//     block is cut but the header line stays.
//   - Quote headers naming neither an "@username" nor our address (quote of a
//     mail that is not one of our notifications, client printing the bare name),
//     or following reply text on the same line: not taken for headers. The
//     latter only when written so, in one text run or in a plain_body: step 2
//     puts the header of an HTML part on its own line.
//   - A quote-only reply re-attaching an image already on the tension: the
//     empty check runs before that attachment is dropped, an empty comment is
//     stored. Accepted.
//   - The first line of such a header when it is hard-wrapped with our address
//     on its second line.
//   - Signatures with neither client markup, "-- " delimiter nor the sender's
//     address (name and phone only in a plain_body, for instance): kept, with
//     the phone numbers masked, except one written bare without a leading 0
//     ("612345678") or with mixed separators ("(555) 123-4567").
//   - Interleaved replies: in a reply interleaved inside a ">"-quoted
//     notification, quoted text is intentionally kept (trailing signatures are
//     still stripped).
//   - Automatic mails without the Auto-Submitted header (some autoresponders
//     and bounces): stored like any reply.
//   - A signature image whose attachment filename does not match its cid, or
//     matches along with another attachment: stays a plain attachment.
//   - Link and image targets: any URL scheme passes (javascript:, data:), remote
//     images too.
//   - "cid:" image references when no attachment is processed (none sent, or
//     storage off).
//
// Cut although written by the sender:
//   - A forward the client wraps in a quote node with nothing below it (Apple
//     Mail's blockquote type=cite): removed like a top-posted quote. Accepted.
//   - Reply text on the same line as a header holding our address, when the
//     Fractale footer is below: the line is cut whole. Only when written so, in
//     one text run or in a plain_body: step 2 never joins them.
//   - Phone-like numbers of the last paragraph when no signature was found:
//     masked, also in a new mail to an organisation.
//   - Answers inside or below an unquoted notification (footer line carries no
//     ">"): the unquoted-footer rule cuts from the quote header or our address
//     to the end. Interleaved and bottom-posted replies on a ">"-quoted
//     notification are kept.
//   - Any last non-blank line starting with one of the EN/FR mail-app footer
//     prefixes (regardless of length), or a last paragraph naming the sender's
//     own address.
func inboundBody(form EmailForm) (msg string, sigCIDs []string) {
	// The From of our outbound mails (web/email/main.go), anchor of the quote in a reply to one of them.
	notifier := "notifications@" + serverDomain

	// Prefer html_body to avoid email line-wrapping artifacts in plain_body
	if strings.TrimSpace(form.HtmlMsg) != "" {
		if stripped, signed, cids, err := StripEmailHTML(form.HtmlMsg); err == nil {
			if md, err := HTMLToMarkdown(stripped); err == nil {
				// NOTE(safety): an empty result stays empty, plain_body lacks the client markup and would leak a signature+quote-only reply.
				return StripEmailQuote(md, form.From, notifier, signed), cids
			}
		}
	}
	// Trimmed so a blank plain_body reads as empty, like the HTML path.
	return strings.TrimSpace(StripEmailQuote(form.Msg, form.From, notifier, false)), nil
}

// decodeInboundEmail validates the Postal signature, decodes the webhook body
// and returns it with the message cleaned by inboundBody and the attachments
// rid of the signature images. On false the response has been written: an HTTP
// error, or a 200 for an automatic mail, which is ignored.
func decodeInboundEmail(w http.ResponseWriter, r *http.Request) (EmailForm, string, bool) {
	if err := ValidatePostalSignature(r, postalWebhookPK); err != nil {
		http.Error(w, err.Error(), 400)
		return EmailForm{}, "", false
	}
	var form EmailForm
	if !decodeBody(w, r, &form) {
		return EmailForm{}, "", false
	}
	// An automatic mail (out of office, auto-generated) would be stored as a comment and re-emailed to every subscriber; 200 so Postal neither retries nor bounces.
	if auto := strings.ToLower(strings.TrimSpace(form.AutoSubmitted)); auto != "" && auto != "no" {
		w.WriteHeader(http.StatusOK)
		return EmailForm{}, "", false
	}
	msg, sigCIDs := inboundBody(form)
	form.Attachments = dropSignatureAttachments(sigCIDs, form.Attachments)
	return form, msg, true
}

// Handle user email responses. Receiving email response from email notifications.
func Notifications(w http.ResponseWriter, r *http.Request) {
	form, msg, ok := decodeInboundEmail(w, r)
	if !ok {
		return
	}
	// Fail closed: a reply reduced to nothing (signature/quote only) is not stored, unless it carries attachments.
	// NOTE(debt): attachments already on the tension are only dropped later (processInboundAttachments), so a quote-only reply re-attaching one passes; accepted.
	if msg == "" && len(form.Attachments) == 0 {
		http.Error(w, "Empty message", 400)
		return
	}
	tid, contractid, err := parseReplyTarget(form.To, form.References)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	uctx, err := db.GetDB().GetUctx("email", form.From)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	createdAt := Now()

	switch {
	case tid != "": // tension reply
		e := model.TensionEventCommentPushed
		history := []*model.EventRef{{
			CreatedAt: &createdAt,
			CreatedBy: &model.UserRef{Username: &uctx.Username},
			EventType: &e,
		}}
		ok, _, err := graph.TensionEventHook(uctx, tid, history, nil)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		if !ok {
			http.Error(w, "access denied", 400)
			return
		}
		cid, err := db.GetDB().AddTensionComment(tid, uctx.Username, msg, createdAt)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		rid, err := db.GetDB().GetByUid(tid, "Tension.receiverid")
		if err != nil || rid == nil {
			http.Error(w, fmt.Sprintf("tension receiver: %v", err), 500)
			return
		}
		rootnameid, _ := codec.Nid2rootid(rid.(string))
		processInboundAttachments(r.Context(), uctx, tid, cid, rootnameid, msg, form.Attachments)
		// Files are written above and the comment declares none: the notifier
		// settles on its first read.
		graph.PublishTensionEvent(model.EventNotif{Uctx: uctx, Tid: tid, History: history})
	case contractid != "": // contract reply
		contract, err := db.GetDB().GetContractHook(contractid)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		ok, err := graph.CanCommentContract(uctx, contract)
		if err != nil {
			http.Error(w, err.Error(), 400)
			return
		}
		if !ok {
			http.Error(w, "access denied", 400)
			return
		}
		cid, err := db.GetDB().AddContractComment(contractid, uctx.Username, msg, createdAt)
		if err != nil {
			http.Error(w, err.Error(), 500)
			return
		}
		// Files anchor on the contract's tension: that is what /file/<id> authorises against.
		rootnameid, _ := codec.Nid2rootid(contract.Tension.Receiverid)
		processInboundAttachments(r.Context(), uctx, contract.Tension.ID, cid, rootnameid, msg, form.Attachments)
		graph.PublishContractEvent(model.ContractNotif{Uctx: uctx, Tid: contract.Tension.ID, Contract: contract, ContractEvent: model.NewComment})
	default:
		http.Error(w, "Unknown references", 400)
	}
}

// Handle email sent to orga. Convert email to tension.
func Mailing(w http.ResponseWriter, r *http.Request) {
	form, msg, ok := decodeInboundEmail(w, r)
	if !ok {
		return
	}
	uctx, err := db.GetDB().GetUctx("email", form.From)
	if err != nil {
		http.Error(w, "You need an account on Fractale to send email to organisation, please visit https://fractale.co \n\n"+err.Error(), 400)
		return
	}
	createdAt := Now()
	createdBy := &model.UserRef{Username: &uctx.Username}

	// Get the nameid of the targeted circle
	toEmail, err := mail.ParseAddress(form.To)
	if err != nil {
		http.Error(w, "RECIPIENT EMAIL NOT FOUND", 400)
		return
	}
	receiverid := strings.ReplaceAll(strings.Split(toEmail.Address, "@")[0], "/", "#")
	filter := `eq(Node.isArchived, false)`
	if ex, _ := db.GetDB().Exists("Node.nameid", receiverid, &filter); !ex {
		http.Error(w, "NAMEID NOT FOUND", 400)
		return
	}

	// Build the tension. Auth, subscription and trace come from CreateTensionHook.
	e := model.TensionEventCreated
	rootnameid, _ := codec.Nid2rootid(receiverid)
	emitterid := codec.MemberIdCodec(rootnameid, uctx.Username)
	history := []*model.EventRef{{
		CreatedAt: &createdAt,
		CreatedBy: createdBy,
		EventType: &e,
	}}
	tension := model.AddTensionInput{
		CreatedAt:  createdAt,
		CreatedBy:  createdBy,
		Emitterid:  emitterid,
		Emitter:    &model.NodeRef{Nameid: &emitterid},
		Receiverid: receiverid,
		Receiver:   &model.NodeRef{Nameid: &receiverid},
		Type:       model.TensionTypeOperational,
		Status:     model.TensionStatusOpen,
		Title:      form.Title,
		Comments: []*model.CommentRef{{
			CreatedAt: &createdAt,
			CreatedBy: createdBy,
			Message:   &msg,
		}},
	}
	var payload model.AddTensionPayload
	err = db.GetDB().AddGraph(*uctx, "tension", tension, nil,
		"tension { id comments { id } }", &payload)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
	if len(payload.Tension) != 1 || payload.Tension[0] == nil || payload.Tension[0].ID == "" {
		http.Error(w, "Unauthorized request. Possibly, name already exists.", 400)
		return
	}
	tid := payload.Tension[0].ID
	// Attachments anchor on the body comment returned by the insert.
	attach := func() {
		comments := payload.Tension[0].Comments
		if len(comments) != 1 || comments[0] == nil || comments[0].ID == "" {
			log.Print("Warning: inbound attachments: initial comment ID missing from tension payload")
			return
		}
		cid := comments[0].ID
		processInboundAttachments(r.Context(), uctx, tid, cid, rootnameid, msg, form.Attachments)
	}
	if err := graph.CreateTensionHook(uctx, tid, history, attach); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
}

// processInboundAttachments writes the Postal-shipped attachment list under
// the freshly-inserted comment, rewrites cid: references in the message in a
// single follow-up upsert, and flips File.embedded on the inline-matched
// fids. Best-effort: any failure (storage unset, bad base64, oversize, S3
// error, DB error) is logged and skipped for that attachment; the comment
// itself stays committed.
//
// Order: parse cid refs → run resolveCIDs over (refs, atts) → write each
// attachment to S3+DB → for inline-matched ones, append a cidRewrite
// resolution carrying the new fid → finally EmbedCommentMessage rewrites
// Comment.message + flips embedded=true on every inline-matched fid in one
// upsert. Sequential within this handler, so no settle coordination needed.
func processInboundAttachments(
	ctx context.Context, uctx *model.UserCtx,
	tid, cid, rootnameid, msg string, atts []InboundAttachment,
) {
	cli := storage.Global()
	if cli == nil || len(atts) == 0 {
		return
	}

	maxCount := ViperPositiveInt("notify.inbound_attachment_max_count", 20)
	perFileBytes := int64(ViperPositiveInt(
		"notify.inbound_attachment_per_file_bytes",
		ViperPositiveInt("storage.max_upload_bytes", 10*1024*1024),
	))
	// Drop re-attached quoted images first, so they can't crowd out real
	// pastes through the count cap nor win the document-order fallback.
	if known, err := db.GetDB().GetTensionFileFingerprints(tid); err != nil {
		log.Printf("Warning: inbound attachments fingerprints: %v", err)
	} else {
		atts = dropKnownAttachments(known, atts)
	}
	if maxCount > 0 && len(atts) > maxCount {
		atts = atts[:maxCount]
	}

	refs := extractCIDRefs(msg)
	pair, resolutions, orphans := resolveCIDs(refs, atts, serverDomain)
	for _, refIdx := range orphans {
		resolutions = append(resolutions, cidResolution{refIdx: refIdx, kind: cidDrop})
	}

	// Invert pair (refIdx->attIdx) into (attIdx->refIdx) for the attachment
	// walk below — we still iterate atts in document order to give the
	// caller predictable storage-key ordering.
	attRefIdx := make(map[int]int, len(pair))
	for refIdx, attIdx := range pair {
		attRefIdx[attIdx] = refIdx
	}

	embedFids := make([]string, 0, len(pair))
	for i, att := range atts {
		raw, err := base64.StdEncoding.DecodeString(att.Data)
		// Release the (potentially large) base64 string immediately —
		// the loop holds `atts` across iterations, so the next 10 MiB
		// payload can be decoded without doubling peak heap.
		atts[i].Data = ""
		if err != nil {
			log.Printf("Warning: inbound attachment %q: bad base64: %v", att.Filename, err)
			continue
		}
		if perFileBytes > 0 && int64(len(raw)) > perFileBytes {
			log.Printf("Warning: inbound attachment %q dropped: %d bytes > %d cap", att.Filename, len(raw), perFileBytes)
			continue
		}
		// Sniff content-type from the bytes — never trust client labels.
		sniffN := 512
		if len(raw) < sniffN {
			sniffN = len(raw)
		}
		ctype := http.DetectContentType(raw[:sniffN])
		safeName := safeFilename(att.Filename)

		fid, err := writeCommentAttachment(ctx, cli,
			rootnameid, tid, cid, uctx.Username,
			safeName, ctype, bytes.NewReader(raw), int64(len(raw)))
		if err != nil {
			log.Printf("Warning: inbound attachment %q: %v", att.Filename, err)
			continue
		}

		if refIdx, inline := attRefIdx[i]; inline {
			resolutions = append(resolutions, cidResolution{
				refIdx: refIdx, kind: cidRewrite, fid: fid,
			})
			embedFids = append(embedFids, fid)
		}
	}

	newMsg := applyCIDResolutions(msg, refs, resolutions)
	if newMsg != msg || len(embedFids) > 0 {
		if err := db.GetDB().EmbedCommentMessage(cid, newMsg, embedFids); err != nil {
			log.Printf("Warning: inbound EmbedCommentMessage: %v", err)
		}
	}
}

// Handle Postal WebHook - redirect it to a matrix channel
func PostalWebhook(w http.ResponseWriter, r *http.Request) {
	// Validate WebHook identity
	if err := ValidatePostalSignature(r, postalWebhookPK); err != nil {
		http.Error(w, err.Error(), 400)
		return
	}

	// Get request string
	body, err := io.ReadAll(r.Body)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}

	err = MatrixJsonSend(string(body), matrixPostalRoom, matrixToken)
	if err != nil {
		http.Error(w, err.Error(), 400)
		return
	}
}
