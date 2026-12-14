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

package auth_test

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"unicode/utf8"

	. "fractale/fractal6.go/web/auth"
)

func TestValidateNameid(t *testing.T) {
	testcases := []struct {
		input string
		want  bool
	}{
		{"test", true},
		{"test#test", true},
		{"test#ok", true},
		{"test#ok#ok", true},
		{"test##ok", true},
		{"test##ok-ok", true},
		{"test#ok#ok#ok", true}, // watchout
		{"", false},
		{"ok", false},
		{"test@", false},
		{"ko#test", false},
		{"test#", false},
		{"test##", false},
		{"#test", false},
		{"test#o", false},
		{"test##ok@", false},
	}

	for _, test := range testcases {
		var got bool = true
		err := ValidateNameid(test.input, "test")
		if err != nil {
			// t.Errorf(err.Error())
			got = false
		}

		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("For p = %s, want %v. Got %v",
				test.input, test.want, got)
		}
	}
}

func TestValidateUsername(t *testing.T) {
	testcases := []struct {
		input string
		want  bool
	}{
		{"test", true},
		{"test0123", true},
		{"test.ok", true},
		{"test-ok", true},
		{"test_ok", true},
		{"tEst0123", false},
		{"te", false},
		{"test-", false},
		{"test.", false},
		{"test_", false},
	}

	for _, test := range testcases {
		var got bool = true
		err := ValidateUsername(test.input)
		if err != nil {
			// t.Errorf(err.Error())
			got = false
		}

		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("For p = %s, want %v. Got %v",
				test.input, test.want, got)
		}
	}
}

func TestValidateName(t *testing.T) {
	testcases := []struct {
		input string
		want  bool
	}{
		{"A", true},
		{"Adrien D.", true},
		{"Zoé Müller", true},
		{"O'Brien", true},
		{"R&D 50%", true},
		{"a^b;c¨d", true},
		{strings.Repeat("é", 100), true},
		{"", false},
		{strings.Repeat("a", 101), false},
		{" Adrien", false},
		{"Adrien ", false},
		{"Adrien {D", false},
		{"Adrien }D", false},
		{`Adrien "D`, false},
		{`Adrien \D`, false},
		{"Adrien `D", false},
		{"Doe, John", false},
		{"Adrien §D", false},
	}

	for _, test := range testcases {
		var got bool = true
		err := ValidateName(test.input)
		if err != nil {
			got = false
			// The error must stay a JSON payload, whatever the message quotes.
			var payload struct {
				Errors []struct {
					Message  string `json:"message"`
					Location string `json:"location"`
				} `json:"errors"`
			}
			if e := json.Unmarshal([]byte(err.Error()), &payload); e != nil {
				t.Errorf("For p = %s, error is not valid JSON: %v", test.input, e)
			} else if len(payload.Errors) != 1 || payload.Errors[0].Message == "" || payload.Errors[0].Location != "name" {
				t.Errorf("For p = %s, unexpected error shape: %s", test.input, err)
			} else if utf8.RuneCountInString(test.input) > 100 && !strings.HasPrefix(payload.Errors[0].Message, "Name too long") {
				// The frontend matches this prefix.
				t.Errorf("For p = %s, want a message starting with 'Name too long'. Got %s", test.input, payload.Errors[0].Message)
			}
		}

		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("For p = %s, want %v. Got %v",
				test.input, test.want, got)
		}
	}
}

func TestSanitizeName(t *testing.T) {
	testcases := []struct {
		input string
		want  string
	}{
		{"Adrien D.", "Adrien D."},
		{"R&D 50%", "R&D 50%"},
		{"  Adrien\t", "Adrien"},
		{"{a}\"b\\c`d,e§f", "_a__b_c_d_e_f"},
		{" Doe, John ", "Doe_ John"},
		{strings.Repeat("é", 150), strings.Repeat("é", 100)},
		{strings.Repeat("a", 99) + " b", strings.Repeat("a", 99)},
		{"", ""},
		{"   ", ""},
	}

	for _, test := range testcases {
		got := SanitizeName(test.input)
		if got != test.want {
			t.Errorf("For p = %q, want %q. Got %q", test.input, test.want, got)
		}
		if got != "" {
			if err := ValidateName(got); err != nil {
				t.Errorf("For p = %q, sanitized name %q is not valid: %v", test.input, got, err)
			}
		}
	}
}

func TestValidateEmail(t *testing.T) {
	testcases := []struct {
		input string
		want  bool
	}{
		{"m@m.m", true},
		{"0@0.0", true},
		{"me@me.me", true},
		{"me0@m0.m0", true},
		{"me.me@me.me.m0", true},
		{"me_me@me_me.m0", true},
		{"me_m-e.@me_me.m0", true},
		{"m@.m", false},
		{"@.m", false},
		{"@me", false},
		{"me@", false},
		{"meme", false},
	}

	for _, test := range testcases {
		var got bool = true
		err := ValidateEmail(test.input)
		if err != nil {
			// t.Errorf(err.Error())
			got = false
		}

		if !reflect.DeepEqual(got, test.want) {
			t.Errorf("For p = %s, want %v. Got %v",
				test.input, test.want, got)
		}
	}
}
