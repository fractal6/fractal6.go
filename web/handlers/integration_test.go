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

package handlers_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"fractale/fractal6.go/db"
	"fractale/fractal6.go/internal/storage"
	"fractale/fractal6.go/internal/testutil"
	"fractale/fractal6.go/web/auth"
	"fractale/fractal6.go/web/email"
	. "fractale/fractal6.go/web/handlers"
	middle6 "fractale/fractal6.go/web/middleware"
)

// testStorageCli is the Garage-backed storage client used by /file/* tests.
// Set in TestMain and registered as the storage package global so the
// cascade-delete async GC (deleteStorageKeysAsync) resolves to the same
// backing.
var testStorageCli *storage.Client

// testRouter is the shared chi router used by all integration tests.
var testRouter chi.Router

// mockEmailServer captures email requests sent during tests.
var mockEmailServer *httptest.Server

func TestMain(m *testing.M) {
	// 1. Override db singleton with test Dgraph addresses
	db.SetTestDB(testutil.TestHTTPAddr+"/graphql", testutil.TestGrpcAddr)

	// 2. Verify test data is present (seeded by cmd/testsetup).
	ex, err := db.GetDB().Exists("User.username", testutil.TestUser, nil)
	if err != nil || !ex {
		log.Fatal("Test data not found. Run 'go run ./cmd/testsetup' first (or use 'make test-integration').")
	}

	// 3. Start mock email server
	mockEmailServer = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		w.Write([]byte(`{"status":"success"}`))
	}))
	defer mockEmailServer.Close()

	// 4. Override email URL to use mock server
	email.SetTestConfig(mockEmailServer.URL, "test-secret")

	// 5. Storage client (Garage from docker-compose.test.yml). Bucket is
	// checked by cmd/testsetup; here we just construct the client and
	// register it as the package global so non-handler callers (e.g.
	// graph.RemoveComment) reuse the same backing.
	cli, err := storage.New(storage.Config{
		Endpoint:  testutil.S3Addr,
		Region:    testutil.S3Region,
		Bucket:    testutil.TestBucket,
		AccessKey: testutil.S3AccessKey,
		SecretKey: testutil.S3SecretKey,
		UseSSL:    false,
	})
	if err != nil {
		log.Fatalf("storage.New: %v", err)
	}
	// Sanity-check connectivity so a misconfigured Garage surfaces with a clear
	// message rather than dozens of test failures.
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	if err := cli.EnsureBucket(ctx); err != nil {
		cancel()
		log.Fatalf("Garage not ready (%v) — run 'make test-integration-up' first", err)
	}
	cancel()
	testStorageCli = cli
	storage.SetGlobal(cli)

	// 6. Build the test router (uses testStorageCli for /file/* routes)
	testRouter = buildTestRouter()

	os.Exit(m.Run())
}

// buildTestRouter creates a chi router with JWT middleware and all handler routes,
// mirroring the production setup in cmd/server.go.
func buildTestRouter() chi.Router {
	r := chi.NewRouter()

	tkMaster := auth.GetTokenMaster()

	// Middleware stack (minimal for tests)
	r.Use(middleware.RequestID)
	r.Use(middle6.JwtVerifier(tkMaster.GetAuth()))
	r.Use(middle6.JwtDecode)
	r.Use(middleware.Timeout(30 * time.Second))

	// GraphQL API
	r.Post("/api", GraphqlHandler(map[string]any{
		"introspection":    false,
		"complexity_limit": int64(1000),
	}))

	// Query routes
	r.Route("/q", func(r chi.Router) {
		top := db.GetDB().GetTopNodeVisibilities
		sub := db.GetDB().GetSubNodeVisibilities
		r.Route("/nodes", func(r chi.Router) {
			r.Post("/sub", SubNodes)
		})
		r.Route("/members", func(r chi.Router) {
			r.Post("/sub", SubMembers)
		})
		r.Route("/labels", func(r chi.Router) {
			r.Post("/top", NodeHolderHandler(top, db.GetDB().GetLabelsIn))
			r.Post("/sub", NodeHolderHandler(sub, db.GetDB().GetLabelsIn))
		})
		r.Route("/roles", func(r chi.Router) {
			r.Post("/top", NodeHolderHandler(top, db.GetDB().GetRolesIn))
			r.Post("/sub", NodeHolderHandler(sub, db.GetDB().GetRolesIn))
		})
		r.Route("/tension_templates", func(r chi.Router) {
			r.Post("/top", NodeHolderHandler(top, db.GetDB().GetTopTensionTemplatesIn))
			r.Post("/sub", NodeHolderHandler(sub, db.GetDB().GetTensionTemplatesIn))
		})
		r.Route("/project_templates", func(r chi.Router) {
			r.Post("/top", NodeHolderHandler(top, db.GetDB().GetTopProjectTemplatesIn))
			r.Post("/sub", NodeHolderHandler(sub, db.GetDB().GetProjectTemplatesIn))
		})
		r.Route("/projects", func(r chi.Router) {
			r.Post("/sub", NodeHolderHandler(sub, db.GetDB().GetProjectsIn))
		})
		r.Route("/tensions", func(r chi.Router) {
			r.Post("/light", TensionsHandler("light"))
			r.Post("/int", TensionsHandler("int"))
			r.Post("/ext", TensionsHandler("ext"))
			r.Post("/all", TensionsHandler("all"))
			r.Post("/count", TensionsCount)
			r.Post("/export", TensionsExport)
		})
	})

	// Signed inbound-email webhooks.
	r.Post("/notifications", Notifications)
	r.Post("/mailing", Mailing)

	// File attachments — same wiring as cmd/server.go.
	r.Route("/file", func(r chi.Router) {
		r.Post("/upload", FileUploadHandler(testStorageCli))
		r.Get("/{id}", FileGetHandler(testStorageCli))
		r.Delete("/{id}", FileDeleteHandler(testStorageCli))
	})

	// Auth routes
	r.Route("/auth", func(r chi.Router) {
		r.Post("/signup", Signup)
		r.Post("/validate", SignupValidate)
		r.Post("/login", Login)
		r.Get("/logout", Logout)
		r.Post("/tokenack", TokenAck)
		r.Post("/updatepassword", UpdatePassword)
		// Organisation
		r.Post("/createorga", CreateOrga)
		r.Post("/createorga/spreadsheet", ImportOrga)
		r.Post("/setusercanjoin", SetUserCanJoin)
		r.Post("/setguestcancreatetension", SetGuestCanCreateTension)
		r.Post("/setlexicon", SetLexicon)
		r.Post("/setistemplatetensiononly", SetIsTemplateTensionOnly)
	})

	return r
}

// doRequest performs an HTTP request against the test router and returns the response recorder.
func doRequest(method, path string, body any, cookies ...*http.Cookie) *httptest.ResponseRecorder {
	var reqBody io.Reader
	if body != nil {
		jsonBytes, err := json.Marshal(body)
		if err != nil {
			panic(fmt.Sprintf("failed to marshal request body: %v", err))
		}
		reqBody = bytes.NewReader(jsonBytes)
	}

	req := httptest.NewRequest(method, path, reqBody)
	req.Header.Set("Content-Type", "application/json")
	for _, c := range cookies {
		req.AddCookie(c)
	}

	rr := httptest.NewRecorder()
	testRouter.ServeHTTP(rr, req)
	return rr
}

// requireStatus fails the test if the response code doesn't match.
func requireStatus(t *testing.T, rr *httptest.ResponseRecorder, want int) {
	t.Helper()
	if rr.Code != want {
		t.Fatalf("expected status %d, got %d: %s", want, rr.Code, rr.Body.String())
	}
}

// requireJWTCookie fails the test if no non-empty jwt cookie is present.
func requireJWTCookie(t *testing.T, rr *httptest.ResponseRecorder) {
	t.Helper()
	for _, c := range rr.Result().Cookies() {
		if c.Name == "jwt" && c.Value != "" {
			return
		}
	}
	t.Fatal("expected jwt cookie in response")
}

// loginAs performs a login and returns the JWT cookie.
func loginAs(username, password string) *http.Cookie {
	rr := doRequest("POST", "/auth/login", map[string]string{
		"username": username,
		"password": password,
	})
	if rr.Code != http.StatusOK {
		panic(fmt.Sprintf("loginAs %s failed with status %d: %s", username, rr.Code, rr.Body.String()))
	}

	for _, c := range rr.Result().Cookies() {
		if c.Name == "jwt" {
			return c
		}
	}
	panic(fmt.Sprintf("loginAs %s: no jwt cookie in response", username))
}
