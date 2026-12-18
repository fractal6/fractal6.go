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
	"testing"

	. "fractale/fractal6.go/internal/tools"
)

func TestHtmlToMarkdown(t *testing.T) {
	tests := []struct {
		name     string
		input    string
		expected string
	}{
		{
			name:     "empty string",
			input:    "",
			expected: "",
		},
		{
			name:     "plain text",
			input:    "hello world",
			expected: "hello world",
		},
		{
			name:     "paragraph",
			input:    "<p>hello world</p>",
			expected: "hello world",
		},
		{
			name:     "bold",
			input:    "<p><strong>bold text</strong></p>",
			expected: "**bold text**",
		},
		{
			name:     "italic",
			input:    "<p><em>italic text</em></p>",
			expected: "*italic text*",
		},
		{
			name:     "link",
			input:    `<a href="https://example.com">click here</a>`,
			expected: "[click here](https://example.com)",
		},
		{
			name:     "data-mention link stripped",
			input:    `<a data-mention="60993e048b3bea14f250e5f4|role">Outils numériques</a>`,
			expected: "Outils numériques",
		},
		{
			name:     "unordered list",
			input:    "<ul><li>item 1</li><li>item 2</li></ul>",
			expected: "- item 1\n- item 2",
		},
		{
			name:     "br becomes line break",
			input:    "line1<br />line2",
			expected: "line1  \nline2",
		},
		{
			name:     "source indentation dropped at line start",
			input:    "line1<br>\n    line2\n    wrapped",
			expected: "line1  \nline2 wrapped",
		},
		{
			name:     "nbsp preserved",
			input:    "a&nbsp;&nbsp;b",
			expected: "a\u00a0\u00a0b",
		},
		{
			name:     "whitespace-only lines collapsed",
			input:    "a<br><br><br><br>b",
			expected: "a\n\nb",
		},
		{
			name:     "emphasis edge whitespace moved outside markers",
			input:    "x<b>\n  bold\n  </b> y <i> it</i>",
			expected: "x **bold** y *it*",
		},
		{
			name:     "nested emphasis edge whitespace",
			input:    "x<b>\n  <i>both</i>\n</b>y",
			expected: "x ***both*** y",
		},
		{
			name:     "whitespace-only emphasis untouched",
			input:    "x<b> </b>y",
			expected: "x** **y",
		},
		{
			name:     "nested bold in paragraph",
			input:    "<p>This is <strong>important</strong> text</p>",
			expected: "This is **important** text",
		},
		{
			name:     "inline code",
			input:    "<p>Use <code>fmt.Println</code> here</p>",
			expected: "Use `fmt.Println` here",
		},
		{
			name:     "fenced code block",
			input:    "<pre><code>func main() {\n  fmt.Println(\"hi\")\n}</code></pre>",
			expected: "```\nfunc main() {\n  fmt.Println(\"hi\")\n}\n```",
		},
		{
			name:     "strikethrough del",
			input:    "<p><del>removed</del></p>",
			expected: "~~removed~~",
		},
		{
			name:     "strikethrough s",
			input:    "<p><s>struck</s></p>",
			expected: "~~struck~~",
		},
		{
			name:     "blockquote",
			input:    "<blockquote><p>quoted text</p></blockquote>",
			expected: "> quoted text",
		},
		{
			name:     "text around a blockquote is set apart by a blank line",
			input:    "before<blockquote>quoted<br>text</blockquote>after",
			expected: "before\n\n> quoted  \n> text\n\nafter",
		},
		{
			name:     "div then blockquote",
			input:    "<div>a</div><blockquote>q</blockquote>",
			expected: "a\n\n> q",
		},
		{
			name:     "nested blockquote",
			input:    "<blockquote><div>a</div><blockquote>b</blockquote><div>c</div></blockquote>",
			expected: "> a\n> \n> > b\n> \n> c",
		},
		{
			name:     "sibling divs are separate lines",
			input:    "<div>a</div><div>b</div>",
			expected: "a  \nb",
		},
		{
			name:     "text then div",
			input:    "a<div>b</div>c",
			expected: "a  \nb  \nc",
		},
		{
			name:     "nested divs add no blank line",
			input:    "<div><div><div>a</div></div></div><div></div><div><div>b<br></div></div>c",
			expected: "a  \nb  \nc",
		},
		{
			name:     "gmail blank line",
			input:    "<div>a</div><div><br></div><div>b</div>",
			expected: "a\n\nb",
		},
		{
			name:     "divs in list items",
			input:    "<ul><li><div>item 1</div></li><li><div>item 2</div><div>more</div></li></ul>",
			expected: "- item 1\n- item 2  \nmore",
		},
		{
			name:     "line breaks in a table cell keep the row on one line",
			input:    "<table><tr><th>h1</th><th>h2</th></tr><tr><td><div>a</div><div>b</div></td><td>c<br>d</td></tr></table>",
			expected: "| h1 | h2 |\n| --- | --- |\n| a b | c d |",
		},
		{
			// Not a pipe table without a header row: a layout table, whose text is not joined.
			name:     "table without header row keeps the lines of its cells",
			input:    "<table><tr><td><div>a</div><div>b</div></td><td>c<br>d</td></tr></table>",
			expected: "| a  \nb | c  \nd |",
		},
		{
			name:     "horizontal rule",
			input:    "<p>above</p><hr><p>below</p>",
			expected: "above\n\n---\n\nbelow",
		},
		{
			name:     "image",
			input:    `<img src="https://example.com/img.png" alt="logo">`,
			expected: "![logo](https://example.com/img.png)",
		},
		{
			name:     "h5",
			input:    "<h5>Title Five</h5>",
			expected: "##### Title Five",
		},
		{
			name:     "h6",
			input:    "<h6>Title Six</h6>",
			expected: "###### Title Six",
		},
		{
			name:     "ordered list",
			input:    "<ol><li>first</li><li>second</li></ol>",
			expected: "1. first\n2. second",
		},
		{
			name:     "nested unordered list",
			input:    "<ul><li>a<ul><li>a1</li><li>a2</li></ul></li><li>b</li></ul>",
			expected: "- a\n  - a1\n  - a2\n- b",
		},
		{
			name:     "simple table",
			input:    "<table><thead><tr><th>Name</th><th>Age</th></tr></thead><tbody><tr><td>Alice</td><td>30</td></tr></tbody></table>",
			expected: "| Name | Age |\n| --- | --- |\n| Alice | 30 |",
		},
		{
			name:     "details with summary",
			input:    "<details><summary>More info</summary><p>Hidden content</p></details>",
			expected: "<details>\n<summary>More info</summary>\n\nHidden content\n\n</details>",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := HTMLToMarkdown(tt.input)
			if err != nil {
				t.Fatalf("HTMLToMarkdown(%q): unexpected error: %v", tt.input, err)
			}
			if got != tt.expected {
				t.Errorf("HTMLToMarkdown(%q):\n  got:  %q\n  want: %q", tt.input, got, tt.expected)
			}
		})
	}
}
