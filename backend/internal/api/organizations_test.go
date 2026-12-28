package api

import (
	"fmt"
	"reflect"
	"testing"
)

func TestOrganizations(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	root, ann, mem, guest, out := newClient(), newClient(), newClient(), newClient(), newClient()
	root.signup("root")
	id := map[string]any{}
	for name, c := range map[string]*client{"ann": ann, "mem": mem, "guest": guest, "out": out} {
		id[name] = c.signup(name)["id"]
	}
	paths := func(c *client, path string) []string {
		t.Helper()
		return kids(c.do("GET", "/api/tree/"+path, nil, 200))
	}
	same := func(got []string, want ...string) {
		t.Helper()
		if len(got)+len(want) > 0 && !reflect.DeepEqual(got, want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
	root.do("POST", "/api/spaces", obj{"key": "OPS", "name": "Root ops"}, 201)

	// Only site administrators create organizations. The root is shared by
	// organizations and spaces, so a key can only be used once there.
	ann.do("POST", "/api/organizations", obj{"key": "ACME", "name": "Acme"}, 403)
	root.do("POST", "/api/organizations", obj{"key": "ops", "name": "x"}, 409)
	root.do("POST", "/api/organizations", obj{"key": "users", "name": "x"}, 400)
	root.do("POST", "/api/organizations", obj{"key": "GLOBEX", "name": " "}, 400)
	root.do("POST", "/api/organizations", obj{"key": "acme", "name": "Acme", "description": "Rockets"}, 201)
	root.do("POST", "/api/organizations", obj{"key": "ACME", "name": "x"}, 409)
	root.do("POST", "/api/organizations", obj{"key": "GLOBEX", "name": "Globex"}, 201)
	root.do("POST", "/api/spaces", obj{"key": "ACME", "name": "x"}, 409)

	member := func(who, role string) {
		t.Helper()
		root.do("PUT", fmt.Sprintf("/api/organizations/acme/members/%v", id[who]), obj{"role": role}, 204)
	}
	member("ann", "admin")
	member("mem", "member")
	root.do("PUT", fmt.Sprintf("/api/organizations/acme/members/%v", id["mem"]), obj{"role": "guest"}, 400)

	// An organization's administrator creates spaces in it, and only in it. The
	// same key can be used in every organization.
	if sp := ann.do("POST", "/api/organizations/acme/spaces", obj{"key": "ops", "name": "Acme ops", "defaultRole": "viewer"}, 201); sp["path"] != "/acme/ops" {
		t.Fatal(sp)
	}
	ann.do("POST", "/api/organizations/acme/spaces", obj{"key": "OPS", "name": "x"}, 409)
	ann.do("POST", "/api/organizations/acme/spaces", obj{"key": "HR", "name": "People"}, 201)
	ann.do("POST", "/api/spaces", obj{"key": "XY", "name": "x"}, 403)
	ann.do("POST", "/api/organizations/globex/spaces", obj{"key": "XY", "name": "x"}, 404)
	mem.do("POST", "/api/organizations/acme/spaces", obj{"key": "XY", "name": "x"}, 403)
	root.do("POST", "/api/organizations/globex/spaces", obj{"key": "OPS", "name": "Globex ops"}, 201)

	// Paths: organization, space, pages.
	ann.do("POST", "/api/tree/acme", obj{"title": "x"}, 400)
	ann.do("POST", "/api/tree/acme/ops", obj{"title": "Guides"}, 201)
	page := ann.do("POST", "/api/tree/acme/ops/guides", obj{"title": "Deploying", "content": "v1"}, 201)
	if page["path"] != "/acme/ops/guides/deploying" {
		t.Fatal(page["path"])
	}
	mem.do("PUT", "/api/tree/acme/ops/guides", obj{"title": "x", "version": 1}, 403)

	// The default role is for members of the organization, not for everyone.
	same(paths(mem, "ACME"), "/acme/ops")
	same(paths(mem, "acme/ops?recursive"), "/acme/ops/guides/deploying", "/acme/ops/guides") // by title
	mem.do("GET", "/api/tree/acme/hr", nil, 404)
	for _, p := range []string{"tree/acme", "tree/acme/ops", "tree/acme/ops/guides", "organizations/acme", "organizations/acme/spaces",
		"organizations/acme/spaces/ops", "organizations/acme/members", fmt.Sprintf("pages/%v", page["id"])} {
		out.do("GET", "/api/"+p, nil, 404)
	}
	same(paths(out, "?recursive"), "/~out")
	if orgs := out.list("/api/organizations"); len(orgs) != 0 {
		t.Fatal(orgs)
	}

	// Its administrators administer every space in it, and nothing else.
	root.do("POST", "/api/organizations/acme/spaces", obj{"key": "FIN", "name": "Finance"}, 201)
	if sp := ann.do("GET", "/api/organizations/acme/spaces/fin", nil, 200); sp["role"] != "admin" {
		t.Fatal(sp)
	}
	ann.do("GET", "/api/tree/globex", nil, 404)
	ann.do("GET", "/api/tree/ops", nil, 404)
	ann.do("PATCH", "/api/organizations/acme", obj{"name": "Acme Inc"}, 200)
	ann.do("DELETE", "/api/organizations/acme", nil, 403)
	mem.do("PATCH", "/api/organizations/acme", obj{"name": "x"}, 403)
	mem.do("GET", "/api/organizations/acme/members", nil, 403)

	// A guest has access to one space without being a member, and sees no more.
	ann.do("PUT", fmt.Sprintf("/api/organizations/acme/spaces/hr/permissions/%v", id["guest"]), obj{"role": "editor"}, 204)
	same(paths(guest, "acme"), "/acme/hr")
	same(paths(guest, ""), "/acme", "/~guest")
	same(paths(guest, "?recursive"), "/acme", "/~guest", "/acme/hr") // spaces by name
	if o := guest.do("GET", "/api/organizations/acme", nil, 200); o["role"] != "guest" {
		t.Fatal(o)
	}
	guest.do("GET", "/api/tree/acme/ops", nil, 404)
	guest.do("GET", "/api/organizations/acme/members", nil, 403)

	// Pages cannot be moved into another space by their path.
	ann.do("PUT", "/api/tree/acme/ops/guides", obj{"title": "Guides", "version": 1, "parent": "/acme/hr"}, 400)
	ann.do("PUT", "/api/tree/acme/ops/guides", obj{"title": "Guides", "version": 1, "parent": "/acme"}, 400)

	// An organization with spaces cannot be deleted.
	root.do("DELETE", "/api/organizations/acme", nil, 409)
	root.do("DELETE", "/api/organizations/globex/spaces/ops", nil, 204)
	root.do("DELETE", "/api/organizations/globex", nil, 204)
	root.do("GET", "/api/tree/globex", nil, 404)

	// Leaving takes away what membership gave.
	ann.do("DELETE", fmt.Sprintf("/api/organizations/acme/members/%v", id["mem"]), nil, 204)
	mem.do("GET", "/api/tree/acme/ops", nil, 404)
}

func TestMoveSpace(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	root, bob := newClient(), newClient()
	root.signup("root")
	bobID := bob.signup("bob")["id"]
	root.do("POST", "/api/spaces", obj{"key": "DOCS", "name": "Docs", "defaultRole": "viewer"}, 201)
	id := root.do("POST", "/api/tree/docs", obj{"title": "Start"}, 201)["id"]
	for _, key := range []string{"ACME", "GLOBEX"} {
		root.do("POST", "/api/organizations", obj{"key": key, "name": key}, 201)
	}
	move := func(from, to string, want int) obj {
		t.Helper()
		return root.do("PATCH", from, obj{"organization": to}, want)
	}
	at := func(c *client, path string, want any) {
		t.Helper()
		if got := c.do("GET", "/api/tree/"+path, nil, 200)["path"]; got != want {
			t.Fatalf("%s leads to %v, want %v", path, got, want)
		}
	}
	bob.do("GET", "/api/tree/docs/start", nil, 200)

	// A move changes who can see the space: now only members of Acme.
	if sp := move("/api/spaces/docs", "acme", 200); sp["path"] != "/acme/docs" {
		t.Fatal(sp)
	}
	bob.do("GET", "/api/tree/acme/docs", nil, 404)
	bob.do("GET", "/api/tree/docs/start", nil, 404)
	root.do("PUT", fmt.Sprintf("/api/organizations/acme/members/%v", bobID), obj{"role": "admin"}, 204)

	// The old addresses still lead to it, and its administrators cannot move it.
	at(bob, "docs", "/acme/docs")
	at(bob, "docs/start", "/acme/docs/start")
	at(bob, "acme/docs/start", "/acme/docs/start")
	if p := bob.do("GET", fmt.Sprintf("/api/pages/%v", id), nil, 200); p["path"] != "/acme/docs/start" {
		t.Fatal(p)
	}
	bob.do("PATCH", "/api/organizations/acme/spaces/docs", obj{"organization": ""}, 403)
	bob.do("PATCH", "/api/organizations/acme/spaces/docs", obj{"organization": "acme", "name": "Docs!"}, 200)

	move("/api/organizations/acme/spaces/docs", "nope", 404)
	move("/api/organizations/acme/spaces/docs", "GLOBEX", 200)
	at(root, "docs/start", "/globex/docs/start")
	at(root, "acme/docs/start", "/globex/docs/start")

	// A real space with the name wins over an old address, and blocks a move.
	root.do("POST", "/api/spaces", obj{"key": "DOCS", "name": "New docs"}, 201)
	at(root, "docs", "/docs")
	move("/api/organizations/globex/spaces/docs", "", 409)
	at(root, "globex/docs/start", "/globex/docs/start")

	// Back at the root, unless it is one of Geeki's own addresses there.
	root.do("DELETE", "/api/spaces/docs", nil, 204)
	move("/api/organizations/globex/spaces/docs", "", 200)
	at(root, "docs/start", "/docs/start")
	root.do("POST", "/api/organizations/acme/spaces", obj{"key": "USERS", "name": "Users"}, 201)
	move("/api/organizations/acme/spaces/users", "", 400)
	move("/api/spaces/~root", "acme", 400)
}
