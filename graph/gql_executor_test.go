//go:build !integration

/*
 * Fractale - Self-organisation for humans.
 * Copyright (C) 2026 Fractale Co
 *
 * This file is part of Fractale.
 */

// Tagged !integration: points the db singleton at a fake Dgraph endpoint,
// which would break the integration suite sharing the same binary.

package graph

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/99designs/gqlgen/graphql/handler"
	"github.com/99designs/gqlgen/graphql/handler/transport"

	"fractale/fractal6.go/db"
	gen "fractale/fractal6.go/graph/generated"
	"fractale/fractal6.go/graph/model"
	"fractale/fractal6.go/internal/testutil"
	"fractale/fractal6.go/web/auth"
)

// gqlServer wires the real executable schema (same as web/handlers.GraphqlHandler)
// onto a fake Dgraph endpoint answering resp.
func gqlServer(t *testing.T, resp string) (*handler.Server, *testutil.GqlReq) {
	t.Helper()
	db.SetTestJWTKeys()
	url, got := testutil.FakeGqlServer(t, resp)
	db.SetTestDB(url, "")

	srv := handler.New(gen.NewExecutableSchema(Init()))
	srv.AddTransport(transport.POST{})
	return srv, got
}

// post runs query/variables through the gqlgen server as a real HTTP request
// and fails on graphql errors.
func post(t *testing.T, srv *handler.Server, query string, variables map[string]any) map[string]any {
	t.Helper()
	out := postRaw(t, srv, query, variables)
	if out["errors"] != nil {
		t.Fatalf("graphql errors: %v", out["errors"])
	}
	return out
}

// postRaw is post without the error check, for requests expected to be refused.
func postRaw(t *testing.T, srv *handler.Server, query string, variables map[string]any) map[string]any {
	t.Helper()
	body, _ := json.Marshal(map[string]any{"query": query, "variables": variables})
	req := httptest.NewRequest("POST", "/api", bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	ctx := context.WithValue(req.Context(), "user_ctx", &model.UserCtx{Username: "testuser", Hit: 1})
	ctx = context.WithValue(ctx, "iat", "2026-01-01T00:00:00Z")
	w := httptest.NewRecorder()
	srv.ServeHTTP(w, req.WithContext(ctx))

	var out map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatalf("response is not JSON (%d): %s", w.Code, w.Body.String())
	}
	return out
}

// The raw bridge forwards gc.RawQuery / gc.Variables untouched, so what a real
// gqlgen request carries is what Dgraph receives. Everything above the bridge
// (parsing, variable coercion, the operation context) is gqlgen's, and this is
// the only test that exercises it instead of a hand-built OperationContext.
func TestGqlServerRawBridgeForwardsVariables(t *testing.T) {
	srv, got := gqlServer(t, `{"data":{"getTension":{"id":"0x1","title":"t1"}}}`)
	query := `query getT($id: ID!) { getTension(id: $id) { id title } }`

	out := post(t, srv, query, map[string]any{"id": "0x1"})

	testutil.CheckRequest(t, got, query, `{"id":"0x1"}`)
	tension, _ := out["data"].(map[string]any)["getTension"].(map[string]any)
	if tension["title"] != "t1" {
		t.Errorf("title = %v, want t1", tension["title"])
	}
}

// firstError returns the message of the first graphql error, "" when there is none.
func firstError(out map[string]any) string {
	errs, _ := out["errors"].([]any)
	if len(errs) == 0 {
		return ""
	}
	msg, _ := errs[0].(map[string]any)["message"].(string)
	return msg
}

// The artefact hooks refuse an invalid name with the ValidateName error, before
// anything is sent to Dgraph. TensionTemplate stands for the five artefact
// types: its name carries no `unique` rule, which needs a DQL backend.
func TestGqlServerArtefactValidatesName(t *testing.T) {
	srv, got := gqlServer(t, `{}`)
	bad := "Bug, urgent"
	want := auth.ValidateName(bad).Error()

	add := `mutation add($input: [AddTensionTemplateInput!]!) { addTensionTemplate(input: $input) { tensionTemplate { id } } }`
	out := postRaw(t, srv, add, map[string]any{"input": []any{map[string]any{
		"rootnameid": "org", "name": bad, "nodes": []any{map[string]any{"nameid": "org"}},
		"is_recursive": false, "title": "t", "comment": "c", "type_": "Operational",
	}}})
	if msg := firstError(out); msg != want {
		t.Errorf("add with an invalid name: got %q, want %q", msg, want)
	}

	update := `mutation update($input: UpdateTensionTemplateInput!) { updateTensionTemplate(input: $input) { tensionTemplate { id } } }`
	patch := func(set map[string]any) map[string]any {
		return map[string]any{"input": map[string]any{
			"filter": map[string]any{"id": []string{"0x1"}},
			"set":    set,
		}}
	}
	out = postRaw(t, srv, update, patch(map[string]any{"name": bad}))
	if msg := firstError(out); msg != want {
		t.Errorf("update with an invalid name: got %q, want %q", msg, want)
	}

	// Without a name the hook goes on to its DQL lookup, which has no backend here.
	out = postRaw(t, srv, update, patch(map[string]any{"title": "t"}))
	if msg := firstError(out); !strings.Contains(msg, "no grpc client") {
		t.Errorf("update without a name did not get past the name check: %q", msg)
	}

	if got.Query != "" {
		t.Errorf("Dgraph was reached despite the refusals: %s", got.Query)
	}
}

// updateUserHook refuses an invalid display name before anything is sent to
// Dgraph; an empty name (clears it) and a patch without a name go through.
func TestGqlServerUpdateUserValidatesName(t *testing.T) {
	srv, got := gqlServer(t, `{"data":{"updateUser":{"user":[{"username":"testuser"}]}}}`)
	query := `mutation patchUser($input: UpdateUserInput!) { updateUser(input: $input) { user { username } } }`
	patch := func(set map[string]any) map[string]any {
		return map[string]any{"input": map[string]any{
			"filter": map[string]any{"username": map[string]any{"eq": "testuser"}},
			"set":    set,
		}}
	}

	bad := "Doe, John"
	out := postRaw(t, srv, query, patch(map[string]any{"name": bad}))
	if msg, want := firstError(out), auth.ValidateName(bad).Error(); msg != want {
		t.Errorf("invalid name: got %q, want %q", msg, want)
	}
	if got.Query != "" {
		t.Errorf("Dgraph was reached despite the refusal: %s", got.Query)
	}

	for _, set := range []map[string]any{{"name": ""}, {"bio": "hello"}} {
		*got = testutil.GqlReq{}
		post(t, srv, query, patch(set))
		if got.Query == "" {
			t.Errorf("patch %v did not reach Dgraph", set)
		}
	}
}
