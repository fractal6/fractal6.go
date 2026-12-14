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

package auth

import (
	"encoding/json"
	"errors"
	"fmt"
	re "regexp"
	"strings"
	"unicode"
	"unicode/utf8"
)

func FormatError(err error, loc string) error {
	return fmt.Errorf(`{
        "errors":[{
            "message": "%s",
            "location": "%s"
        }]
    }`, err.Error(), loc)
}

// Library errors
var (
	ErrBadUsernameFormat = errors.New(`{
        "errors":[{
            "message":"Please enter a valid username. Special characters (@:!,?%. etc) are not allowed.",
            "location": "username"
        }]
    }`)
	ErrUsernameTooLong = errors.New(`{
        "errors":[{
            "message":"Username too long.",
            "location": "username"
        }]
    }`)
	ErrUsernameTooShort = errors.New(`{
        "errors":[{
            "message":"Username too short.",
            "location": "username"
        }]
    }`)
	ErrUpperCaseUsername = errors.New(`{
        "errors":[{
            "message":"Username must be in lower case.",
            "location": "username"
        }]
    }`)

	ErrBadNameidFormat = errors.New(`{
        "errors":[{
            "message":"Please enter a valid name.",
            "location": "nameid"
        }]
    }`)
	ErrNameTooLong = errors.New(`{
        "errors":[{
            "message":"Name too long.",
            "location": "name"
        }]
    }`)
	ErrNameTooShort = errors.New(`{
        "errors":[{
            "message":"Name too short.",
            "location": "name"
        }]
    }`)
	ErrBadEmailFormat = errors.New(`{
        "errors":[{
            "message":"Please enter a valid email.",
            "location": "email"
        }]
    }`)
	ErrEmailTooLong = errors.New(`{
        "errors":[{
            "message":"Email too long.",
            "location": "name"
        }]
    }`)
	ErrWrongPassword = errors.New(`{
        "errors":[{
            "message":"Wrong Password.",
            "location": "password"
        }]
    }`)
	ErrPasswordTooShort = errors.New(`{
        "errors":[{
            "message":"Password too short.",
            "location": "password"
        }]
    }`)
	ErrPasswordTooLong = errors.New(`{
        "errors":[{
            "message":"Password too long.",
            "location": "password"
        }]
    }`)
	ErrPasswordRequirements = errors.New(`{
        "errors":[{
            "message":"Password need to contains at least one number and one letter.",
            "location": "password"
        }]
    }`)
	ErrReserverdNamed = errors.New(`{
        "errors":[{
            "message":"This name already exists, please use another one.",
            "location": "name"
        }]
    }`)
	// Upsert error
	ErrUsernameExist = errors.New(`{
        "errors":[{
            "message":"Username already exists.",
            "location": "username"
        }]
    }`)
	ErrEmailExist = errors.New(`{
        "errors":[{
            "message":"Email already exists.",
            "location": "email"
        }]
    }`)
	// User Rights
	ErrCantLogin = errors.New(`{
        "errors":[{
            "message": "You are not authorized to login.",
            "location": ""
        }]
    }`)
)

var (
	stripReg       *re.Regexp
	specialReg     *re.Regexp
	reservedURIReg *re.Regexp
	numReg         *re.Regexp
	letterReg      *re.Regexp
	safeWordReg    *re.Regexp
	emailReg       *re.Regexp
)

func init() {
	reservedURI := `\(\)\?\|\&\=\+\/\[\[` + `\s`
	special := `\@\#\<\>\{\}\%\"\'\!\\` + "`" + `\*\^\%\;\~¨:,$£§`
	// --
	reservedURIReg = re.MustCompile(`[` + reservedURI + `]`) // nameid
	specialReg = re.MustCompile(`[` + special + `]`)         // nameid
	// --
	stripReg = re.MustCompile(`^\s|\s$`)
	numReg = re.MustCompile(`[0-9]`)
	letterReg = re.MustCompile(`[a-zA-Z]`)
	// --
	safeWordReg = re.MustCompile(`^[\w\.\-]+$`)                   // username
	emailReg = re.MustCompile(`^[\w\.\-\+]+@[\w\.\-]+\.[\w\-]+$`) // email
}

//
// Format Validation
//

const (
	// nameForbidden is the single source of the characters refused in a name.
	// NOTE(safety): `"` and `\` must stay, names are spliced unescaped into DQL strings (setFieldById for Tension.title, rewriteLabelEvents, exists for the unique rule).
	nameForbidden = "{}\"\\`,§"
	nameMaxLen    = 100 // in characters
)

// nameError encodes msg with encoding/json: the forbidden characters it may quote need escaping.
func nameError(msg string) error {
	d, _ := json.Marshal(map[string]any{
		"errors": []map[string]string{{"message": msg, "location": "name"}},
	})
	return errors.New(string(d))
}

// ValidateName is the validation of every name written by a user (user, node and artefact names).
func ValidateName(n string) error {
	// Size control
	if n == "" {
		return nameError("Name too short (1 character min).")
	}
	if utf8.RuneCountInString(n) > nameMaxLen {
		// The frontend matches the "Name too long" prefix.
		return nameError(fmt.Sprintf("Name too long (%d characters max).", nameMaxLen))
	}

	// Character control
	if strings.TrimSpace(n) != n {
		return nameError("Name cannot start or end with a space.")
	}
	if strings.ContainsAny(n, nameForbidden) {
		return nameError("Name cannot contain any of: " + strings.Join(strings.Split(nameForbidden, ""), " "))
	}
	return nil
}

// SanitizeName rewrites a name so it passes ValidateName, unless nothing is left of it (org import only).
func SanitizeName(n string) string {
	n = strings.Map(func(r rune) rune {
		if strings.ContainsRune(nameForbidden, r) {
			return '_'
		}
		return r
	}, strings.TrimSpace(n))
	if r := []rune(n); len(r) > nameMaxLen {
		n = string(r[:nameMaxLen])
	}
	// The cut may end on a space.
	return strings.TrimSpace(n)
}

func ValidateUsername(u string) error {
	// Size control
	if len(u) > 42 {
		return ErrUsernameTooLong
	}
	if len(u) < 3 {
		return ErrUsernameTooShort
	}

	// Character control
	if matchReg(u, stripReg) {
		return ErrBadUsernameFormat
	}
	if !matchReg(u, safeWordReg) {
		return ErrBadUsernameFormat
	}

	// Only lower characters
	if !containsLowerCaseAlphaOnly(u) {
		return ErrUpperCaseUsername
	}

	for _, l := range []byte{u[0], u[len(u)-1]} {
		if l == '.' || l == '-' || l == '_' {
			return ErrBadUsernameFormat
		}
	}

	return nil
}

func ValidateNameid(nameid string, rootnameid string) error {
	ns := strings.Split(nameid, "#")
	if len(ns) == 0 {
		return ErrBadNameidFormat
	}

	for i, n := range ns {
		if i == 0 && n != rootnameid {
			return ErrBadNameidFormat
		}
		if i == 1 && len(ns) == 3 && n == "" {
			// assume role under root node
			continue
		}

		// Size control
		if len(n) > 42 {
			return ErrNameTooLong
		}
		if len(n) < 2 {
			return ErrNameTooShort
		}

		// character control
		if matchReg(n, stripReg) {
			return ErrBadNameidFormat
		}
		if matchReg(n, specialReg) {
			return ErrBadNameidFormat
		}
		if matchReg(n, reservedURIReg) {
			return ErrReserverdNamed
		}
	}

	return nil
}

func ValidateEmail(s string) error {
	// Size control
	if len(s) > 100 {
		return ErrUsernameTooLong
	}
	if len(s) < 3 {
		return ErrUsernameTooShort
	}

	// Character control
	if matchReg(s, stripReg) {
		return ErrBadEmailFormat
	}
	if !matchReg(s, emailReg) {
		return ErrBadEmailFormat
	}

	return nil
}

func ValidatePassword(p string) error {
	// Size control — bcrypt rejects inputs over 72 bytes.
	if len(p) < 8 {
		return ErrPasswordTooShort
	}
	if len(p) > 72 {
		return ErrPasswordTooLong
	}
	if !(numReg.MatchString(p) && letterReg.MatchString(p)) {
		return ErrPasswordRequirements
	}
	return nil
}

// This secondary validation method is here ensure compatibility between
// old user that may not satisfy the primary validation method.
// @hint: this could be used to sent email alert if password to weak.
func ValidateSimplePassword(p string) error {
	// Size control — bcrypt rejects inputs over 72 bytes.
	if len(p) < 8 {
		return ErrPasswordTooShort
	}
	if len(p) > 72 {
		return ErrPasswordTooLong
	}
	return nil
}

//
// String utils
//

func matchReg(s string, regexp *re.Regexp) bool {
	return regexp.MatchString(s)
}

func containsLowerCaseAlphaOnly(s string) bool {
	for _, char := range s {
		if unicode.IsLetter(char) {
			if !unicode.IsLower(char) {
				return false
			}
		}
	}
	return true
}
