package api

import (
	"fmt"
	"strings"
	"testing"
)

func TestComments(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	root, vic, eve, out := newClient(), newClient(), newClient(), newClient()
	root.signup("root")
	vicID, eveID := vic.signup("vic")["id"], eve.signup("eve")["id"]
	out.signup("out")
	root.do("POST", "/api/spaces", obj{"key": "OPS", "name": "Ops"}, 201)
	root.do("PUT", fmt.Sprintf("/api/spaces/ops/permissions/%v", vicID), obj{"role": "viewer"}, 204)
	root.do("PUT", fmt.Sprintf("/api/spaces/ops/permissions/%v", eveID), obj{"role": "editor"}, 204)
	root.do("POST", "/api/tree/ops", obj{"title": "Guides"}, 201)
	root.do("POST", "/api/tree/ops/guides", obj{"title": "Deploying"}, 201)
	counts := func(name string, left, kaizepted float64) {
		t.Helper()
		u := root.do("GET", "/api/users/"+name, nil, 200)
		if u["kaizenments"] != left || u["kaizepted"] != kaizepted {
			t.Fatalf("%s left %v, kaizepted %v; want %v, %v", name, u["kaizenments"], u["kaizepted"], left, kaizepted)
		}
	}
	counts("vic", 0, 0)

	// A viewer cannot edit the page, but can comment on it.
	vic.do("PUT", "/api/tree/ops/guides", obj{"title": "Guides", "version": 1}, 403)
	plain := vic.do("POST", "/api/comments/ops/guides", obj{"content": " Thanks! "}, 201)
	if plain["content"] != "Thanks!" || plain["kaizen"] != false || plain["kaizepted"] != false || plain["author"].(obj)["username"] != "vic" {
		t.Fatal(plain)
	}
	kaizen := vic.do("POST", "/api/comments/ops/guides/deploying", obj{"content": "Add a diagram", "kaizen": true}, 201)
	if kaizen["page"].(obj)["path"] != "/ops/guides/deploying" {
		t.Fatal(kaizen)
	}
	vic.do("POST", "/api/comments/ops/guides", obj{"content": "  "}, 400)
	vic.do("POST", "/api/comments/ops/guides", obj{"content": strings.Repeat("é", maxComment+1)}, 400)
	vic.do("POST", "/api/comments/ops/guides", obj{"content": strings.Repeat("é", maxComment)}, 201)
	vic.do("POST", "/api/comments/ops", obj{"content": "x"}, 400)
	vic.do("GET", "/api/comments/", nil, 400)

	// A page has its own comments, a space those of all its pages.
	for path, want := range map[string]int{"ops/guides": 2, "ops/guides/deploying": 1, "ops": 3, "ops?kaizen": 1, "ops/guides?kaizen": 0} {
		if got := len(vic.list("/api/comments/" + path)); got != want {
			t.Fatalf("%s: %d comments, want %d", path, got, want)
		}
	}

	p, k := fmt.Sprintf("/api/comments/%v", plain["id"]), fmt.Sprintf("/api/comments/%v", kaizen["id"])
	out.do("GET", "/api/comments/ops/guides", nil, 404)
	out.do("POST", "/api/comments/ops/guides", obj{"content": "x"}, 404)
	out.do("PATCH", k, obj{"kaizepted": true}, 404)
	out.do("DELETE", k, nil, 404)

	// Only its author changes a comment, only space admins kaizept it.
	eve.do("PATCH", k, obj{"content": "x"}, 403)
	root.do("PATCH", k, obj{"content": "x"}, 403)
	root.do("PATCH", k, obj{"kaizen": false}, 403)
	vic.do("PATCH", k, obj{"kaizepted": true}, 403)
	eve.do("PATCH", k, obj{"kaizepted": true}, 403)
	root.do("PATCH", p, obj{"kaizepted": true}, 400) // not a kaizenment
	vic.do("PATCH", k, obj{"content": "x", "kaizepted": true}, 400)
	kaizept := func(yes bool) obj {
		t.Helper()
		c := root.do("PATCH", k, obj{"kaizepted": yes}, 200)
		if c["kaizepted"] != yes || (c["kaizeptedBy"] != nil) != yes || (c["kaizeptedAt"] != nil) != yes {
			t.Fatal(c)
		}
		return c
	}
	counts("vic", 1, 0) // pending
	if c := kaizept(true); c["kaizeptedBy"].(obj)["username"] != "root" {
		t.Fatal(c)
	}
	counts("vic", 1, 1)
	kaizept(false)
	counts("vic", 1, 0)
	if n := len(eve.list("/api/comments/ops?kaizen")); n != 1 { // pending ones are not hidden
		t.Fatalf("%d kaizenments", n)
	}
	kaizept(true)

	// Kaizepting your own suggestion is allowed, but earns nothing.
	own := root.do("POST", "/api/comments/ops/guides", obj{"content": "Mine", "kaizen": true}, 201)
	root.do("PATCH", fmt.Sprintf("/api/comments/%v", own["id"]), obj{"kaizepted": true}, 200)
	counts("root", 1, 0)
	root.do("DELETE", fmt.Sprintf("/api/comments/%v", own["id"]), nil, 204)
	counts("root", 0, 0)

	// Saving without a change keeps it kaizepted, a new text is pending again.
	if c := vic.do("PATCH", k, obj{"content": "Add a diagram"}, 200); c["kaizepted"] != true {
		t.Fatal(c)
	}
	if c := vic.do("PATCH", k, obj{"content": "Add two diagrams"}, 200); c["kaizepted"] != false || c["kaizen"] != true {
		t.Fatal(c)
	}
	counts("vic", 1, 0)
	if c := vic.do("PATCH", k, obj{"kaizen": false}, 200); c["kaizen"] != false || c["content"] != "Add two diagrams" {
		t.Fatal(c)
	}
	vic.do("PATCH", p, obj{"kaizen": true}, 200)

	// Authors and space admins delete.
	eve.do("DELETE", k, nil, 403)
	vic.do("DELETE", k, nil, 204)
	root.do("DELETE", p, nil, 204)
	root.do("DELETE", p, nil, 404)

	// Without access to the page, its author cannot get at a comment either.
	mine := vic.do("POST", "/api/comments/ops/guides", obj{"content": "x"}, 201)
	root.do("DELETE", fmt.Sprintf("/api/spaces/ops/permissions/%v", vicID), nil, 204)
	vic.do("DELETE", fmt.Sprintf("/api/comments/%v", mine["id"]), nil, 404)

	// Comments go with their page.
	root.do("DELETE", "/api/tree/ops/guides", nil, 204)
	root.do("DELETE", fmt.Sprintf("/api/comments/%v", mine["id"]), nil, 404)
	if n := len(root.list("/api/comments/ops")); n != 0 {
		t.Fatalf("%d comments left", n)
	}
}
