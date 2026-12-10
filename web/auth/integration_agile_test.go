//go:build integration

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

// Node-artefact authority (labels, projects, boards) must follow the circle's own
// governance mode. The tree lives in its own org (agileorg) so the extra roles do
// not leak into the sec-org/test-org assertions of the other suites.

package auth_test

import (
	"context"
	"fmt"
	"strings"
	"testing"

	"fractale/fractal6.go/db"
	"fractale/fractal6.go/graph/model"
	"fractale/fractal6.go/internal/testutil"
	"fractale/fractal6.go/web/auth"
	"fractale/fractal6.go/web/sessions"
)

// The seeded tree. No circle has a Coordinator and the org has no Owner, so the
// only thing that can grant authority is the Agile rule.
//
//	agileorg                    (Coordinated)  member: testuser, testuser2
//	  ├── agileorg#agile        (Agile)        peer: testuser    project: agile-project
//	  └── agileorg#coord        (Coordinated)  peer: testuser    project: coord-project
const (
	agileCircle = "agileorg#agile"
	coordCircle = "agileorg#coord"
)

func nqAgileNode(blank, nameid, type_, mode, parent string) string {
	s := fmt.Sprintf(`
		%[1]s <dgraph.type> "Node" .
		%[1]s <Node.nameid> %[2]q .
		%[1]s <Node.rootnameid> "agileorg" .
		%[1]s <Node.name> %[2]q .
		%[1]s <Node.type_> %[3]q .
		%[1]s <Node.mode> %[4]q .
		%[1]s <Node.visibility> "Private" .
		%[1]s <Node.isArchived> "false" .
		%[1]s <Node.isRoot> "%[5]t" .
	`, blank, nameid, type_, mode, parent == "")
	if parent != "" {
		s += fmt.Sprintf(`
		%[1]s <Node.parent> %[2]s .
		%[2]s <Node.children> %[1]s .
	`, blank, parent)
	}
	return s
}

func nqAgileRole(blank, nameid, roleType, mode, parent, userVar string) string {
	return nqAgileNode(blank, nameid, "Role", mode, parent) + fmt.Sprintf(`
		%[1]s <Node.role_type> %[2]q .
		%[1]s <Node.first_link> %[3]s .
		%[3]s <User.roles> %[1]s .
	`, blank, roleType, userVar)
}

func nqAgileProject(blank, nameid, parentnameid, node string) string {
	return fmt.Sprintf(`
		%[1]s <dgraph.type> "Project" .
		%[1]s <Project.nameid> %[2]q .
		%[1]s <Project.name> %[2]q .
		%[1]s <Project.rootnameid> "agileorg" .
		%[1]s <Project.parentnameid> %[3]q .
		%[1]s <Project.status> "Open" .
		%[1]s <Project.peerCanEditProject> "false" .
		%[1]s <Project.guestCanEditProject> "false" .
		%[1]s <Project.nodes> %[4]s .
		%[4]s <Node.projects> %[1]s .
	`, blank, nameid, parentnameid, node)
}

// seedAgileTree seeds the tree and returns the blank-node -> uid map.
func seedAgileTree(t *testing.T) map[string]string {
	t.Helper()
	set := nqAgileNode("_:org", "agileorg", "Circle", "Coordinated", "") +
		nqAgileRole("_:m1", "agileorg##@"+testutil.TestUser, "Member", "Coordinated", "_:org", "uid(u1)") +
		nqAgileRole("_:m2", "agileorg##@"+testutil.TestUser2, "Member", "Coordinated", "_:org", "uid(u2)") +
		nqAgileNode("_:agile", agileCircle, "Circle", "Agile", "_:org") +
		nqAgileRole("_:peera", agileCircle+"#peer", "Peer", "Agile", "_:agile", "uid(u1)") +
		nqAgileNode("_:coord", coordCircle, "Circle", "Coordinated", "_:org") +
		nqAgileRole("_:peerc", coordCircle+"#peer", "Peer", "Coordinated", "_:coord", "uid(u1)") +
		nqAgileProject("_:pagile", "agile-project", agileCircle, "_:agile") +
		nqAgileProject("_:pcoord", "coord-project", coordCircle, "_:coord")

	users := `
			u1 as var(func: eq(User.username, "` + testutil.TestUser + `"))
			u2 as var(func: eq(User.username, "` + testutil.TestUser2 + `"))`
	bustRoles := func() {
		// The 12s role cache is shared with the other tests.
		sessions.GetCache().Del(context.Background(), testutil.TestUser+"roles", testutil.TestUser2+"roles")
	}

	res, err := db.GetDB().UpsertDql(db.QueryMut{Q: "query {" + users + "\n\t\t}", M: []db.X{{S: set}}}, map[string]string{})
	if err != nil {
		t.Fatalf("seed agile tree: %v", err)
	}
	uids := res.Uids
	t.Cleanup(func() {
		var q, del strings.Builder
		q.WriteString("query {" + users)
		i := 0
		for _, uid := range uids {
			fmt.Fprintf(&q, "\n\t\t\tx%d as var(func: uid(%s))", i, uid)
			fmt.Fprintf(&del, "\n\t\t\tuid(x%d) * * .", i)
			fmt.Fprintf(&del, "\n\t\t\tuid(u1) <User.roles> uid(x%d) .", i)
			fmt.Fprintf(&del, "\n\t\t\tuid(u2) <User.roles> uid(x%d) .", i)
			i++
		}
		q.WriteString("\n\t\t}")
		if _, err := db.GetDB().Gamma(db.QueryMut{Q: q.String(), M: []db.X{{D: del.String()}}}, nil); err != nil {
			t.Logf("cleanup agile tree: %v", err)
		}
		bustRoles()
	})
	bustRoles()
	return uids
}

func nodeRefs(nameids ...string) []model.NodeRef {
	refs := make([]model.NodeRef, len(nameids))
	for i := range nameids {
		refs[i] = model.NodeRef{Nameid: &nameids[i]}
	}
	return refs
}

// TestCheckNodesAuth_FollowsNodeMode covers the gate of the label/project/template
// hooks: a Peer has authority in its Agile circle, not in a Coordinated one.
func TestCheckNodesAuth_FollowsNodeMode(t *testing.T) {
	seedAgileTree(t)

	cases := []struct {
		name     string
		username string
		nameid   string
		want     bool
	}{
		{"peer of an Agile circle", testutil.TestUser, agileCircle, true},
		{"peer of a Coordinated circle", testutil.TestUser, coordCircle, false},
		{"org member without a role in the Agile circle", testutil.TestUser2, agileCircle, false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			// passAll is the flag used when creating an artefact, !passAll when editing one.
			for _, passAll := range []bool{true, false} {
				uctx := &model.UserCtx{Username: c.username, NoCache: true}
				got, err := auth.CheckNodesAuth(uctx, nodeRefs(c.nameid), passAll)
				if err != nil {
					t.Fatalf("CheckNodesAuth(passAll=%v) error: %v", passAll, err)
				}
				if got != c.want {
					t.Errorf("CheckNodesAuth(%s, %s, passAll=%v) = %v, want %v", c.username, c.nameid, passAll, got, c.want)
				}
			}
		})
	}
}

// TestCheckNodesAuth_PassAll verifies that passAll requires authority on every node
// whatever their order (testuser has it on agileCircle only), and that !passAll
// requires it on any of them.
func TestCheckNodesAuth_PassAll(t *testing.T) {
	seedAgileTree(t)

	cases := []struct {
		name    string
		nodes   []string
		passAll bool
		want    bool
	}{
		{"all: granted first, denied last", []string{agileCircle, coordCircle}, true, false},
		{"all: denied first, granted last", []string{coordCircle, agileCircle}, true, false},
		{"all: every node granted", []string{agileCircle, agileCircle}, true, true},
		{"any: granted first, denied last", []string{agileCircle, coordCircle}, false, true},
		{"any: denied first, granted last", []string{coordCircle, agileCircle}, false, true},
		{"any: every node denied", []string{coordCircle, coordCircle}, false, false},
		{"all: no node", nil, true, true},
		{"any: no node", nil, false, true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			uctx := &model.UserCtx{Username: testutil.TestUser, NoCache: true}
			got, err := auth.CheckNodesAuth(uctx, nodeRefs(c.nodes...), c.passAll)
			if err != nil {
				t.Fatalf("CheckNodesAuth error: %v", err)
			}
			if got != c.want {
				t.Errorf("CheckNodesAuth(%v, passAll=%v) = %v, want %v", c.nodes, c.passAll, got, c.want)
			}
		})
	}
}

// TestCheckProjectAuth_FollowsNodeMode covers the gate of the board hooks (columns,
// cards, drafts) with both project flags off and no collaborator.
func TestCheckProjectAuth_FollowsNodeMode(t *testing.T) {
	uids := seedAgileTree(t)

	cases := []struct {
		name     string
		username string
		project  string
		want     bool
	}{
		{"peer edits the board of its Agile circle", testutil.TestUser, "pagile", true},
		{"peer cannot edit the board of a Coordinated circle", testutil.TestUser, "pcoord", false},
		{"org member without a role in the Agile circle", testutil.TestUser2, "pagile", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			uctx := &model.UserCtx{Username: c.username, NoCache: true}
			got, err := auth.CheckProjectAuth(uctx, uids[c.project])
			if err != nil {
				t.Fatalf("CheckProjectAuth error: %v", err)
			}
			if got != c.want {
				t.Errorf("CheckProjectAuth(%s, %s) = %v, want %v", c.username, c.project, got, c.want)
			}
		})
	}
}
