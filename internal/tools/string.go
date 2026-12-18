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
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"io"
	"strings"
	"unicode"
	"unicode/utf8"

	re "regexp"
)

func IsDigit(s byte) bool {
	return unicode.IsDigit(rune(s))
}

func CleanString(data string, quote bool) string {
	var d string = data
	d = strings.ReplaceAll(d, `\n`, "")
	d = strings.ReplaceAll(d, "\n", "")
	space := re.MustCompile(`\s+`)
	d = space.ReplaceAllString(d, " ")
	if quote {
		d = QuoteString(d)
	}
	return d
}

// QuoteString escapes a string for safe embedding inside a JSON string value.
func QuoteString(data string) string {
	b, _ := json.Marshal(data)
	// Strip surrounding quotes added by json.Marshal
	return string(b[1 : len(b)-1])
}

func PrettyString(str string) (string, error) {
	var prettyJSON bytes.Buffer
	if err := json.Indent(&prettyJSON, []byte(str), "", "    "); err != nil {
		return "", err
	}
	return prettyJSON.String(), nil
}

func RemoveCodeBlocks(msg string) string {
	var split []string

	split = strings.Split(msg, "```")
	if len(split)%2 == 1 {
		var subsplit []string
		for i := 0; i < len(split); i += 2 {
			subsplit = append(subsplit, split[i])
		}
		msg = strings.Join(subsplit, " ")
	}

	split = strings.Split(msg, "`")
	if len(split)%2 == 1 {
		var subsplit []string
		for i := 0; i < len(split); i += 2 {
			subsplit = append(subsplit, split[i])
		}
		msg = strings.Join(subsplit, " ")
	}

	return msg
}

func FindUsernames(msg string) []string {
	// r := re.MustCompile(`(^|\s|[^\w\[\` + "`" + `])@([\w\-\.]+)\b`)
	r := re.MustCompile(`(^|\s|[^\w\[])@([\w\-\.]+)\b`)
	all := r.FindAllStringSubmatch(msg, -1)
	match := []string{}
	for _, m := range all {
		match = append(match, m[2])
	}
	return match
}

// InlineImageRe matches a markdown image token `![alt](url)` and captures the URL
// portion. THE inline-paste matcher: the settle poll's count (here) and
// rewriteMessageForFile (web/handlers/files.go) both use it, so they cannot diverge.
var InlineImageRe = re.MustCompile(`!\[[^\]]*\]\(([^)\s]+)\)`)

// CountInlineImageCandidates returns the number of `![alt](url)` references
// in `msg` whose URL is a plausible inline-paste filename — no scheme, no
// path separator, and not data:/cid:. Code regions are masked via
// MaskCodeRegions so filenames mentioned in fenced/inline code do not count.
//
// Used by the notifier settle poll (graph/notifications.go): a pending paste still
// carries its bare filename, a landed one has been rewritten to /file/<id>.
// Plain (non-inline) attachments leave no token and are invisible here.
func CountInlineImageCandidates(msg string) int {
	if msg == "" {
		return 0
	}
	masked := MaskCodeRegions(msg)
	matches := InlineImageRe.FindAllStringSubmatch(masked, -1)
	n := 0
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		u := m[1]
		if u == "" {
			continue
		}
		// Reject any URL that carries a path separator or a scheme delimiter:
		// only bare paste filenames qualify, matching rewriteMessageForFile.
		if strings.ContainsAny(u, "/:") {
			continue
		}
		n++
	}
	return n
}

// MaskCodeRegions replaces fenced (``` and ~~~) blocks and inline backtick
// spans with same-length runs of spaces, so regex matches against the masked
// string have offsets that line up with the original. Filenames mentioned
// inside code are thereby invisible to matchers.
//
// Triple-fence detection is line-anchored. Inline backticks span until the
// next backtick on the same line; mismatched ticks degrade to no-mask
// (acceptable: the user gets best-effort behaviour, not a security gate).
func MaskCodeRegions(s string) string {
	out := []byte(s)
	n := len(out)

	// Fenced blocks first.
	mask := func(from, to int) {
		for i := from; i < to && i < n; i++ {
			if out[i] != '\n' {
				out[i] = ' '
			}
		}
	}
	for _, fence := range []string{"```", "~~~"} {
		i := 0
		for {
			start := indexAfterNewline(out, i, fence)
			if start < 0 {
				break
			}
			// Find end of opening fence line.
			lineEnd := indexByte(out, start, '\n')
			if lineEnd < 0 {
				lineEnd = n
			}
			// Find matching closing fence at start of a line.
			end := indexAfterNewline(out, lineEnd+1, fence)
			if end < 0 {
				// Unclosed fence: mask through EOF.
				mask(start, n)
				break
			}
			closeLineEnd := indexByte(out, end, '\n')
			if closeLineEnd < 0 {
				closeLineEnd = n
			}
			mask(start, closeLineEnd)
			i = closeLineEnd
		}
	}

	// Inline backticks (single-line spans).
	for i := 0; i < n; i++ {
		if out[i] != '`' {
			continue
		}
		// Find closing backtick on the same line.
		end := -1
		for j := i + 1; j < n; j++ {
			if out[j] == '\n' {
				break
			}
			if out[j] == '`' {
				end = j
				break
			}
		}
		if end < 0 {
			continue
		}
		mask(i, end+1)
		i = end
	}
	return string(out)
}

// indexByte returns the index of the first occurrence of c at or after start; -1 if none.
func indexByte(b []byte, start int, c byte) int {
	for i := start; i < len(b); i++ {
		if b[i] == c {
			return i
		}
	}
	return -1
}

// indexAfterNewline returns the index of `needle` if it appears at the start
// of a line (or at the start of the buffer) at or after start; -1 if none.
func indexAfterNewline(b []byte, start int, needle string) int {
	for i := start; i+len(needle) <= len(b); i++ {
		if string(b[i:i+len(needle)]) != needle {
			continue
		}
		if i == 0 || b[i-1] == '\n' {
			return i
		}
	}
	return -1
}

func FindTensions(msg string) []string {
	r := re.MustCompile(`(^|\s|[^\w\[])(0x[0-9a-f]+)\b`)
	all := r.FindAllStringSubmatch(msg, -1)
	match := []string{}
	for _, m := range all {
		match = append(match, m[2])
	}
	return match
}

func ToGoNameFormat(name string) string {
	if name == "id" {
		return "ID"
	}
	var l []string
	for _, s := range strings.Split(name, "_") {
		l = append(l, strings.ToUpper(s[:1])+s[1:])
	}
	goName := strings.Join(l, "")
	return goName
}

func ToTypeName(name string) string {
	l := strings.Split(name, ".")
	typeName := l[len(l)-1]
	return typeName
}

// Compression / Decompression
func Pack64(s string) string {
	var b bytes.Buffer
	gz := gzip.NewWriter(&b)
	if _, err := gz.Write([]byte(s)); err != nil {
		panic(err)
	}
	if err := gz.Flush(); err != nil {
		panic(err)
	}
	if err := gz.Close(); err != nil {
		panic(err)
	}
	c := base64.StdEncoding.EncodeToString(b.Bytes())
	return c
}

func Unpack64(c string) string {
	data, _ := base64.StdEncoding.DecodeString(c)
	rdata := bytes.NewReader(data)
	r, _ := gzip.NewReader(rdata)
	s, _ := io.ReadAll(r)
	return string(s)
}

//
// String splitting
//

// SplitCamelCase splits the camelcase word and returns a list of words. It also
// supports digits. Both lower camel case and upper camel case are supported.
// For more info please check: http://en.wikipedia.org/wiki/CamelCase
//
// Examples
//
//	"" =>                     [""]
//	"lowercase" =>            ["lowercase"]
//	"Class" =>                ["Class"]
//	"MyClass" =>              ["My", "Class"]
//	"MyC" =>                  ["My", "C"]
//	"HTML" =>                 ["HTML"]
//	"PDFLoader" =>            ["PDF", "Loader"]
//	"AString" =>              ["A", "String"]
//	"SimpleXMLParser" =>      ["Simple", "XML", "Parser"]
//	"vimRPCPlugin" =>         ["vim", "RPC", "Plugin"]
//	"GL11Version" =>          ["GL", "11", "Version"]
//	"99Bottles" =>            ["99", "Bottles"]
//	"May5" =>                 ["May", "5"]
//	"BFG9000" =>              ["BFG", "9000"]
//	"BöseÜberraschung" =>     ["Böse", "Überraschung"]
//	"Two  spaces" =>          ["Two", "  ", "spaces"]
//	"BadUTF8\xe2\xe2\xa1" =>  ["BadUTF8\xe2\xe2\xa1"]
//
// Splitting rules
//
//  1. If string is not valid UTF-8, return it without splitting as
//     single item array.
//  2. Assign all unicode characters into one of 4 sets: lower case
//     letters, upper case letters, numbers, and all other characters.
//  3. Iterate through characters of string, introducing splits
//     between adjacent characters that belong to different sets.
//  4. Iterate through array of split strings, and if a given string
//     is upper case:
//     if subsequent string is lower case:
//     move last character of upper case string to beginning of
//     lower case string
func SplitCamelCase(src string) (entries []string) {
	// don't split invalid utf8
	if !utf8.ValidString(src) {
		return []string{src}
	}
	entries = []string{}
	var runes [][]rune
	lastClass := 0
	class := 0
	// split into fields based on class of unicode character
	for _, r := range src {
		switch true {
		case unicode.IsLower(r):
			class = 1
		case unicode.IsUpper(r):
			class = 2
		case unicode.IsDigit(r):
			class = 3
		default:
			class = 4
		}
		if class == lastClass {
			runes[len(runes)-1] = append(runes[len(runes)-1], r)
		} else {
			runes = append(runes, []rune{r})
		}
		lastClass = class
	}
	// handle upper case -> lower case sequences, e.g.
	// "PDFL", "oader" -> "PDF", "Loader"
	for i := 0; i < len(runes)-1; i++ {
		if unicode.IsUpper(runes[i][0]) && unicode.IsLower(runes[i+1][0]) {
			runes[i+1] = append([]rune{runes[i][len(runes[i])-1]}, runes[i+1]...)
			runes[i] = runes[i][:len(runes[i])-1]
		}
	}
	// construct []string from results
	for _, s := range runes {
		if len(s) > 0 {
			entries = append(entries, string(s))
		}
	}
	return
}

func Humanize(src string) (t string) {
	return strings.Join(SplitCamelCase(src), " ")
}

// NameidEncoder sanitizes a string for use as a nameid component.
// Mirrors the frontend (Elm) nameidEncoder: replaces separator-like chars with '-',
// removes bracket-like chars with '_', and collapses consecutive '-' or '_'.
func NameidEncoder(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ToLower(s)

	var buf strings.Builder
	buf.Grow(len(s))
	for _, c := range s {
		switch c {
		case ' ', '/', '=', '?', '#', '&', '|', '%', '\\':
			buf.WriteByte('-')
		case '@', '(', ')', '<', '>', '[', ']', '{', '}', '"', '`', '\'':
			buf.WriteByte('_')
		default:
			buf.WriteRune(c)
		}
	}
	result := buf.String()
	result = cleanDup(result, "-")
	result = cleanDup(result, "_")
	return result
}

// cleanDup collapses consecutive occurrences of sep into a single one
// and trims leading/trailing sep.
func cleanDup(s, sep string) string {
	double := sep + sep
	for strings.Contains(s, double) {
		s = strings.ReplaceAll(s, double, sep)
	}
	s = strings.Trim(s, sep)
	return s
}
