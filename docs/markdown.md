# Markdown Rendering

The frontend renders its own markdown. The backend converts in both directions for email:

- **Outbound** (notifications): markdown -> HTML, `web/email/main.go`.
- **Inbound** (email replies, Holaspirit import): HTML -> markdown, `internal/tools/markdown.go`.

## Outbound pipeline

goldmark converts markdown to HTML, then bluemonday sanitises it.

The parser drops `RawHTMLParser` from the default inline set, so bare `<tension>`-like
tokens stay literal instead of being swallowed as raw HTML. Extensions: GFM, plus a
custom `<details>`/`<summary>` extension (`web/email/goldmark_details.go`) whose body
is regular markdown. Soft line breaks become `<br>` (`WithHardWraps`).

The sanitizer is `UGCPolicy()` extended with `<details>`/`<summary>`, an inline
`style` attribute (needed by the details wrapper div), and a URL-scheme allowlist of
`http`, `https`, `mailto`, `cid`. `cid:` is required by the inline-attachment
rewriter; `javascript:` and everything else is denied.

## File attachments

Bodies may contain `![](/file/<id>)` references. They are rewritten in
`web/email/attachments.go` *after* the goldmark conversion and *before* the
sanitisation: embedded images within the caps become `cid:` inline attachments,
everything else falls back to an absolute `/file/<id>` URL that only resolves
anonymously for Public orgs. Plain attachments never appear in the body — they ship as
Postal attachments plus a footer link list.

The inbound direction (email replies carrying `cid:` refs) is resolved in
`web/handlers/cid.go`. See [file storage](file-storage.md) for both flows.

## Inbound pipeline

An inbound mail is stored as a comment and re-emailed to every subscriber, so the
sender's signature and the quoted notification must be removed first: what is left of
them is published. Automatic mails (`Auto-Submitted` header: out of office,
auto-generated) are ignored altogether, with a 200. `inboundBody`
(`web/handlers/mailer.go`) prefers Postal's `html_body` over the wrapped plain body,
then:

1. `StripEmailHTML` (`internal/tools/email.go`): structural pre-pass on the raw
   HTML. Mail clients mark the signature and the quote with their own classes/ids, the
   most reliable signal there is; it has to run first because the sanitizer of the next
   step drops those attributes. A quote it keeps (content follows it) is put in its own
   paragraph. It also reports the `cid:` images of the removed signature, whose
   attachments are dropped (see [file storage](file-storage.md)).
2. `HTMLToMarkdown` (`internal/tools/markdown.go`): bluemonday allowlist, then a walk of
   the HTML tree. Whitespace is collapsed like a browser (outside `<pre>`), so client
   source indentation never becomes an indented code block. Blocks do not share a line
   with their neighbours: a `<div>` is on its own line, a `<blockquote>` has a blank line
   around it, so a reply is never glued to a quote header or to quoted text.
3. `StripEmailQuote` (`internal/tools/email.go`): text-level stripping of what markup
   cannot tell. A quote is only cut when it holds our notification footer: a quote
   header alone proves nothing, a sentence can be shaped like one.

Without an HTML part, only step 3 runs on `plain_body`.

What exactly is removed, how it is recognised, by which function, and the known gaps:
see the table in the doc comment of `inboundBody`. It is the reference, update it when a
rule changes.

The pipeline fails closed: when nothing is left the result is empty, never the
unstripped original, and an empty HTML result does not fall back to `plain_body`. A
reply (`Notifications`) that is empty and carries no attachment is refused with a 400;
a mail to an organisation (`Mailing`) still creates its tension from the subject.

Tests: the rules in `internal/tools/email_test.go` (`TestStripEmailHTML` on the whole
HTML chain, `TestStripEmailQuote` on text), the wiring and order of the steps in
`web/handlers/mailer_test.go` (`TestInboundBody`, `TestDecodeInboundEmail`).
