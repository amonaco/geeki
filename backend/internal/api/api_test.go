package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"

	"geeki/internal/store"
)

func init() { hashCost = bcrypt.MinCost }

type client struct {
	t    *testing.T
	http *http.Client
	base string
}

func newServer(t *testing.T, cfg Config) (newClient func() *client) {
	t.Helper()
	st, err := store.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(New(st, cfg))
	t.Cleanup(func() { srv.Close(); st.Close() })
	return func() *client {
		jar, _ := cookiejar.New(nil)
		return &client{t, &http.Client{Jar: jar}, srv.URL}
	}
}

type obj = map[string]any

// do sends a request, checks the status and decodes a JSON object if there is one.
func (c *client) do(method, path string, body any, want int) obj {
	c.t.Helper()
	raw := c.raw(method, path, body, want)
	out := obj{}
	json.Unmarshal(raw, &out)
	return out
}

func (c *client) list(path string) []obj {
	c.t.Helper()
	var out []obj
	if err := json.Unmarshal(c.raw("GET", path, nil, 200), &out); err != nil {
		c.t.Fatal(err)
	}
	return out
}

func (c *client) raw(method, path string, body any, want int) []byte {
	c.t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, c.base+path, bytes.NewReader(b))
	res, err := c.http.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	if res.StatusCode != want {
		c.t.Fatalf("%s %s: got %d, want %d: %s", method, path, res.StatusCode, want, raw)
	}
	return raw
}

func (c *client) signup(name string) obj {
	c.t.Helper()
	return c.do("POST", "/api/auth/register", obj{
		"username": name, "email": name + "@example.com", "displayName": name, "password": "password-" + name,
		"captcha": c.captcha(),
	}, 201)
}

func TestAuthAndProfile(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	alice, bob := newClient(), newClient()

	alice.do("GET", "/api/me", nil, 401)
	if u := alice.signup("alice"); u["isAdmin"] != true {
		t.Fatal("first user should be a site admin")
	}
	if u := bob.signup("bob"); u["isAdmin"] != false {
		t.Fatal("second user should not be a site admin")
	}

	// isAdmin in a sign-up body must be ignored.
	mallory := newClient()
	if u := mallory.do("POST", "/api/auth/register", obj{"username": "mallory", "email": "m@example.com",
		"displayName": "M", "password": "password-m", "isAdmin": true, "captcha": mallory.captcha()}, 201); u["isAdmin"] != false {
		t.Fatal("sign-up must not grant admin")
	}

	newClient().do("POST", "/api/auth/register", obj{"username": "ALICE", "email": "x@example.com",
		"displayName": "A", "password": "12345678", "captcha": mallory.captcha()}, 409)
	newClient().do("POST", "/api/auth/login", obj{"login": "bob", "password": "nope"}, 401)
	newClient().do("POST", "/api/auth/login", obj{"login": "ghost", "password": "nope"}, 401)

	bob2 := newClient()
	bob2.do("POST", "/api/auth/login", obj{"login": "BOB@example.com", "password": "password-bob"}, 200)
	if u := bob.do("PATCH", "/api/me", obj{"jobTitle": "Engineer"}, 200); u["jobTitle"] != "Engineer" || u["displayName"] != "bob" {
		t.Fatalf("profile: %v", u)
	}
	if _, leaked := alice.do("GET", "/api/users/bob", nil, 200)["email"]; leaked {
		t.Fatal("public profile must not include the email")
	}

	// Changing the password signs out the other sessions only.
	bob.do("POST", "/api/me/password", obj{"currentPassword": "wrong", "newPassword": "new-password"}, 400)
	bob.do("POST", "/api/me/password", obj{"currentPassword": "password-bob", "newPassword": "new-password"}, 204)
	bob.do("GET", "/api/me", nil, 200)
	bob2.do("GET", "/api/me", nil, 401)

	bob.do("POST", "/api/auth/logout", nil, 204)
	bob.do("GET", "/api/me", nil, 401)
}

func TestSignupDisabled(t *testing.T) {
	newClient := newServer(t, Config{})
	admin := newClient()
	admin.signup("root") // the first account is always allowed
	newClient().do("POST", "/api/auth/register", obj{"username": "bob", "email": "bob@example.com",
		"displayName": "Bob", "password": "12345678"}, 403)
	admin.do("POST", "/api/admin/users", obj{"username": "bob", "email": "bob@example.com",
		"displayName": "Bob", "password": "12345678"}, 201)
	newClient().do("POST", "/api/auth/login", obj{"login": "bob", "password": "12345678"}, 200)
}

func TestAdminUsers(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	admin, bob := newClient(), newClient()
	adminID := admin.signup("root")["id"]
	bobPath := fmt.Sprintf("/api/admin/users/%v", bob.signup("bob")["id"])

	bob.do("GET", "/api/admin/users", nil, 403)
	bob.do("PATCH", bobPath, obj{"isAdmin": true}, 403)
	admin.do("PATCH", fmt.Sprintf("/api/admin/users/%v", adminID), obj{"isAdmin": false}, 409)

	admin.do("PATCH", bobPath, obj{"isActive": false}, 200)
	bob.do("GET", "/api/me", nil, 401)
	bob.do("POST", "/api/auth/login", obj{"login": "bob", "password": "password-bob"}, 401)
}

func TestAdminEditUser(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	admin, bob, carol := newClient(), newClient(), newClient()
	adminPath := fmt.Sprintf("/api/admin/users/%v", admin.signup("root")["id"])
	bobPath := fmt.Sprintf("/api/admin/users/%v", bob.signup("bob")["id"])
	carol.signup("carol")
	bob.do("POST", "/api/tree/~bob", obj{"title": "Notes"}, 201)

	carol.do("GET", bobPath, nil, 403)
	carol.do("PATCH", bobPath, obj{"displayName": "X"}, 403)
	admin.do("GET", "/api/admin/users/999", nil, 404)

	u := admin.do("PATCH", bobPath, obj{"username": "Robert", "email": "robert@example.com",
		"displayName": "Robert", "jobTitle": "SRE", "bio": "Hi"}, 200)
	if u["username"] != "robert" || u["email"] != "robert@example.com" || u["jobTitle"] != "SRE" || u["isActive"] != true {
		t.Fatalf("user = %v", u)
	}
	// The personal space moves with the username, and the session survives.
	if n := len(kids(bob.do("GET", "/api/tree/~robert", nil, 200))); n != 1 {
		t.Fatalf("got %d pages, want 1", n)
	}
	bob.do("GET", "/api/spaces/~bob", nil, 404)

	// A rejected change must not be saved in part.
	admin.do("PATCH", bobPath, obj{"displayName": "Lost", "username": "carol"}, 409)
	admin.do("PATCH", bobPath, obj{"displayName": "Lost", "email": "carol@example.com"}, 409)
	admin.do("PATCH", bobPath, obj{"displayName": "Lost", "username": "no spaces"}, 400)
	admin.do("PATCH", bobPath, obj{"displayName": "Lost", "password": "short"}, 400)
	if u := admin.do("GET", bobPath, nil, 200); u["displayName"] != "Robert" || u["username"] != "robert" {
		t.Fatalf("user = %v", u)
	}

	// A new password ends the user's sessions.
	admin.do("PATCH", bobPath, obj{"password": "brand-new-pw"}, 200)
	bob.do("GET", "/api/me", nil, 401)
	bob.do("POST", "/api/auth/login", obj{"login": "robert", "password": "password-bob"}, 401)
	bob.do("POST", "/api/auth/login", obj{"login": "robert", "password": "brand-new-pw"}, 200)

	admin.do("PATCH", adminPath, obj{"password": "brand-new-pw"}, 400) // own password: only via the profile
}

func TestSpacePermissions(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	admin, bob, carol := newClient(), newClient(), newClient()
	admin.signup("root")
	bobID := bob.signup("bob")["id"]
	carolID := carol.signup("carol")["id"]

	bob.do("POST", "/api/spaces", obj{"key": "BOB", "name": "Bob's"}, 403)
	admin.do("POST", "/api/spaces", obj{"key": "eng", "name": "Engineering"}, 201)
	admin.do("POST", "/api/spaces", obj{"key": "ENG", "name": "Again"}, 409)
	page := admin.do("POST", "/api/tree/eng", obj{"title": "Home"}, 201)
	pagePath := "/api/tree/eng/home"
	if page["path"] != "/eng/home" {
		t.Fatalf("path = %v", page["path"])
	}
	permalink := fmt.Sprintf("/api/pages/%v", page["id"])
	bobPerm := fmt.Sprintf("/api/spaces/ENG/permissions/%v", bobID)

	// No access: the space looks like it does not exist.
	bob.do("GET", "/api/spaces/ENG", nil, 404)
	bob.do("GET", "/api/tree/eng", nil, 404)
	bob.do("GET", pagePath, nil, 404)
	bob.do("GET", permalink, nil, 404)
	bob.do("PUT", bobPerm, obj{"role": "admin"}, 404)
	if n := len(bob.list("/api/spaces")); n != 1 {
		t.Fatalf("bob should see only his own space, got %d", n)
	}

	// Viewer: read only.
	admin.do("PUT", bobPerm, obj{"role": "viewer"}, 204)
	bob.do("GET", pagePath, nil, 200)
	bob.do("POST", "/api/tree/eng", obj{"title": "X"}, 403)
	bob.do("PUT", pagePath, obj{"title": "X", "version": 1}, 403)
	bob.do("DELETE", pagePath, nil, 403)

	// Editor: pages, but not permissions.
	admin.do("PUT", bobPerm, obj{"role": "editor"}, 204)
	bob.do("PUT", pagePath, obj{"title": "Home", "content": "hi", "version": 1}, 200)
	bob.do("PUT", bobPerm, obj{"role": "admin"}, 403)
	bob.do("PATCH", "/api/spaces/ENG", obj{"name": "X"}, 403)

	// Space admin can hand out access without being a site admin.
	admin.do("PUT", bobPerm, obj{"role": "admin"}, 204)
	bob.do("PUT", fmt.Sprintf("/api/spaces/ENG/permissions/%v", carolID), obj{"role": "viewer"}, 204)
	carol.do("GET", pagePath, nil, 200)

	// Revoking takes effect at once, and the default role opens a space to all.
	admin.do("DELETE", bobPerm, nil, 204)
	bob.do("GET", pagePath, nil, 404)
	admin.do("PATCH", "/api/spaces/ENG", obj{"defaultRole": "viewer"}, 200)
	bob.do("GET", pagePath, nil, 200)
	bob.do("DELETE", pagePath, nil, 403)
	admin.do("PATCH", "/api/spaces/ENG", obj{"defaultRole": "admin"}, 400)
}

func TestImportUsers(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	admin, bob := newClient(), newClient()
	admin.signup("root")
	bob.signup("bob")
	send := func(c *client, csv string, want int) obj {
		t.Helper()
		res, err := c.http.Post(c.base+"/api/admin/users/import", "text/csv", strings.NewReader(csv))
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		out := obj{}
		json.NewDecoder(res.Body).Decode(&out)
		if res.StatusCode != want {
			t.Fatalf("got %d, want %d: %v", res.StatusCode, want, out)
		}
		return out
	}
	send(bob, "username,email,name\nx1,x1@example.com,X\n", 403)

	// One bad row and nobody is created; every problem is reported by line.
	out := send(admin, "username,email,name,password\nann,ann@example.com,Ann,\n\nBOB,new@example.com,Bob,\nann,ann2@example.com,Ann,\ncy,ANN@example.com,Cy,\nd!,d@example.com,D,\neve,eve@example.com,Eve,short\n", 400)
	var lines []any
	for _, p := range out["problems"].([]any) {
		lines = append(lines, p.(obj)["line"])
	}
	if fmt.Sprint(lines) != "[4 5 6 7 8]" {
		t.Fatalf("problems = %v", out["problems"])
	}
	if n := len(admin.list("/api/admin/users")); n != 2 {
		t.Fatalf("got %d users, want 2", n)
	}
	for _, bad := range []string{"", "username,email\nx1,x@example.com\n", "username,email,name\n", "username,email,name,admin\nx1,x@example.com,X,yes\n",
		"username,email,name\nx1,x@example.com\n", "username,email,name\nx1,x@example.com,Jos\xe9\n", "username,email,name,Full Name\nx1,x@example.com,X,Y\n"} {
		send(admin, bad, 400)
	}

	// As exported by Excel where the comma is the decimal separator.
	out = send(admin, "\ufeffUsername;E-mail;Full name;Job title;Password\r\nAnn;ann@example.com;\"Ann; Lee\";SRE;\r\ncy;cy@example.com;Cy;;cy-password\r\n", 201)
	made := out["passwords"].([]any)
	if out["created"] != 2.0 || len(made) != 1 || made[0].(obj)["username"] != "ann" {
		t.Fatalf("import = %v", out)
	}
	ann := newClient()
	if u := ann.do("POST", "/api/auth/login", obj{"login": "ann", "password": made[0].(obj)["password"]}, 200); u["displayName"] != "Ann; Lee" || u["jobTitle"] != "SRE" || u["isAdmin"] != false {
		t.Fatalf("ann = %v", u)
	}
	ann.do("GET", "/api/tree/~ann", nil, 200)
	newClient().do("POST", "/api/auth/login", obj{"login": "cy", "password": "cy-password"}, 200)
}

func TestDeleteSpace(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	admin, bob := newClient(), newClient()
	admin.signup("root")
	bobID := bob.signup("bob")["id"]
	admin.do("POST", "/api/spaces", obj{"key": "ENG", "name": "Engineering"}, 201)
	admin.do("POST", "/api/spaces", obj{"key": "OPS", "name": "Operations"}, 201)
	kept := admin.do("POST", "/api/tree/ops", obj{"title": "Kept"}, 201)

	// A nested tree, with a second revision, must go away with the space.
	parent := "/api/tree/eng"
	var paths []string
	for _, title := range []string{"A", "B", "C"} {
		p := admin.do("POST", parent, obj{"title": title}, 201)
		parent = "/api/tree" + p["path"].(string)
		paths = append(paths, parent, fmt.Sprintf("/api/pages/%v", p["id"]))
	}
	admin.do("PUT", paths[0], obj{"title": "A", "content": "x", "version": 1}, 200)

	bob.do("DELETE", "/api/spaces/ENG", nil, 404)
	bobPerm := fmt.Sprintf("/api/spaces/ENG/permissions/%v", bobID)
	admin.do("PUT", bobPerm, obj{"role": "editor"}, 204)
	bob.do("DELETE", "/api/spaces/ENG", nil, 403)
	admin.do("PUT", bobPerm, obj{"role": "admin"}, 204)
	bob.do("DELETE", "/api/spaces/ENG", nil, 204)

	admin.do("GET", "/api/spaces/ENG", nil, 404)
	for _, p := range paths {
		admin.do("GET", p, nil, 404)
	}
	admin.do("GET", fmt.Sprintf("/api/pages/%v", kept["id"]), nil, 200)

	// The key is free again, and starts out empty.
	admin.do("POST", "/api/spaces", obj{"key": "ENG", "name": "Engineering"}, 201)
	if n := len(kids(admin.do("GET", "/api/tree/eng", nil, 200))); n != 0 {
		t.Fatalf("recreated space has %d pages", n)
	}

	bob.do("DELETE", "/api/spaces/~bob", nil, 400)
}

func TestPersonalSpace(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	admin, bob := newClient(), newClient()
	adminID := admin.signup("root")["id"]
	bob.signup("bob")

	bob.do("POST", "/api/tree/~bob", obj{"title": "Notes"}, 201)
	admin.do("GET", "/api/spaces/~bob", nil, 404) // private even from site admins
	bob.do("PUT", fmt.Sprintf("/api/spaces/~bob/permissions/%v", adminID), obj{"role": "viewer"}, 204)
	if sp := admin.do("GET", "/api/spaces/~bob", nil, 200); sp["role"] != "viewer" {
		t.Fatalf("role = %v, want viewer", sp["role"])
	}
}

func kids(node obj) (paths []string) {
	for _, c := range node["children"].([]any) {
		paths = append(paths, c.(obj)["path"].(string))
	}
	return paths
}

func TestPageTree(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	c, bob := newClient(), newClient()
	c.signup("root")
	bob.signup("bob")
	c.do("POST", "/api/spaces", obj{"key": "OPS", "name": "Operations"}, 201)
	c.do("POST", "/api/spaces", obj{"key": "users", "name": "Reserved"}, 400)
	mk := func(parent, title, want string) obj {
		t.Helper()
		p := c.do("POST", "/api/tree"+parent, obj{"title": title}, 201)
		if p["path"] != want {
			t.Fatalf("path = %v, want %v", p["path"], want)
		}
		return p
	}
	leads := func(from, to string) obj {
		t.Helper()
		p := c.do("GET", "/api/tree"+from, nil, 200)
		if p["path"] != to {
			t.Fatalf("%s leads to %v, want %v", from, p["path"], to)
		}
		return p
	}
	is := func(got []string, want ...string) {
		t.Helper()
		if fmt.Sprint(got) != fmt.Sprint(want) {
			t.Fatalf("got %v, want %v", got, want)
		}
	}

	guides := mk("/ops", "Guides", "/ops/guides")
	mk("/ops/guides", "Deploying & Rollback!", "/ops/guides/deploying-rollback")
	mk("/ops/guides/deploying-rollback", "Overview", "/ops/guides/deploying-rollback/overview")
	mk("/ops/guides", "Overview", "/ops/guides/overview") // names repeat in other folders
	mk("/ops", "Configuração", "/ops/configuração")
	mk("/ops", "C", "/ops/c")
	mk("/ops", "C++", "/ops/c-2")
	mk("/ops", "???", "/ops/page")
	c.do("POST", "/api/tree/ops", obj{"title": "guides"}, 409)
	c.do("POST", "/api/tree/", obj{"title": "X"}, 400)
	c.do("POST", "/api/tree/ops/nope", obj{"title": "X"}, 404)
	c.do("DELETE", "/api/tree/ops", nil, 400) // spaces have their own safeguard

	// Each level lists what is directly inside it.
	root := c.do("GET", "/api/tree/", nil, 200)
	if is(kids(root), "/ops", "/~root"); root["type"] != "root" {
		t.Fatalf("root = %v", root)
	}
	is(kids(bob.do("GET", "/api/tree/", nil, 200)), "/~bob")
	bob.do("GET", "/api/tree/ops", nil, 404)
	bob.do("GET", "/api/tree/ops/guides", nil, 404)
	is(kids(leads("/OPS/Guides/", "/ops/guides")), "/ops/guides/deploying-rollback", "/ops/guides/overview")
	is(kids(c.do("GET", "/api/tree/ops/guides?recursive", nil, 200)),
		"/ops/guides/deploying-rollback", "/ops/guides/deploying-rollback/overview", "/ops/guides/overview")

	// Cycles, other spaces and stale versions are refused.
	put := func(path string, body obj, want int) obj {
		t.Helper()
		return c.do("PUT", "/api/tree"+path, body, want)
	}
	put("/ops/guides", obj{"title": "Guides", "parent": "/ops/guides", "version": 1}, 400)
	put("/ops/guides", obj{"title": "Guides", "parent": "/ops/guides/overview", "version": 1}, 400)
	put("/ops/guides", obj{"title": "Guides", "parent": "/~root", "version": 1}, 400)
	put("/ops/guides", obj{"title": "Guides", "parent": "/", "version": 1}, 400)
	put("/ops/guides", obj{"title": "Guides", "version": 9}, 409)

	// Renaming moves everything below; old addresses and the permalink still work.
	if p := put("/ops/guides", obj{"title": "Handbook", "version": 1}, 200); p["path"] != "/ops/handbook" || p["version"] != 2.0 {
		t.Fatalf("renamed page = %v", p)
	}
	leads("/ops/guides/deploying-rollback/overview", "/ops/handbook/deploying-rollback/overview")
	if p := c.do("GET", fmt.Sprintf("/api/pages/%v", guides["id"]), nil, 200); p["path"] != "/ops/handbook" {
		t.Fatalf("permalink leads to %v", p["path"])
	}
	put("/ops/handbook/deploying-rollback", obj{"title": "Deploying", "parent": "/ops", "version": 1}, 200)
	leads("/ops/guides/deploying-rollback/overview", "/ops/deploying/overview")
	put("/ops/deploying", obj{"title": "DEPLOYING", "version": 2}, 200) // same name, no parent: stays
	leads("/ops/deploying", "/ops/deploying")
	mk("/ops", "Guides", "/ops/guides") // a new page takes the name over
	leads("/ops/guides", "/ops/guides")
	put("/ops/deploying/overview", obj{"title": "Overview", "parent": "/ops/handbook", "version": 1}, 409)

	// Deleting a page moves its children up, renaming them if the name is taken.
	mk("/ops/deploying", "C", "/ops/deploying/c")
	mk("/ops/deploying", "Deploying", "/ops/deploying/deploying")
	c.do("DELETE", "/api/tree/ops/deploying", nil, 204)
	leads("/ops/overview", "/ops/overview")
	leads("/ops/c-3", "/ops/c-3")
	leads("/ops/deploying", "/ops/deploying")
	c.do("GET", "/api/tree/ops/deploying/c", nil, 404)
}

func TestPageHistory(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	c, outsider := newClient(), newClient()
	c.signup("root")
	outsider.signup("bob")
	c.do("POST", "/api/tree/~root", obj{"title": "Plan", "content": "one"}, 201)
	path := "/api/tree/~root/plan"
	c.do("PUT", path, obj{"title": "Plan B", "content": "two", "version": 1}, 200)
	c.do("PUT", path, obj{"title": "Stale", "content": "lost", "version": 1}, 409) // leaves no revision

	revs := c.list(path + "?history")
	if len(revs) != 2 || revs[0]["version"] != 2.0 || revs[1]["title"] != "Plan" {
		t.Fatalf("revisions = %v", revs)
	}
	if r := c.do("GET", path+"?version=1", nil, 200); r["content"] != "one" || r["author"].(obj)["username"] != "root" {
		t.Fatalf("revision 1 = %v", r)
	}
	c.do("GET", path+"?version=3", nil, 404)
	c.do("GET", path+"?version=x", nil, 404)
	c.do("GET", "/api/tree/~root?history", nil, 400) // spaces have no versions
	outsider.do("GET", path+"?history", nil, 404)
	outsider.do("GET", path+"?version=1", nil, 404)
}

func TestCrossOriginWriteRejected(t *testing.T) {
	newClient := newServer(t, Config{SignupEnabled: true})
	c := newClient()
	for _, h := range [][2]string{{"Sec-Fetch-Site", "cross-site"}, {"Origin", "https://evil.example"}} {
		req, _ := http.NewRequest("POST", c.base+"/api/auth/logout", nil)
		req.Header.Set(h[0], h[1])
		res, err := c.http.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		res.Body.Close()
		if res.StatusCode != 403 {
			t.Errorf("%s: got %d, want 403", h[0], res.StatusCode)
		}
	}
}
