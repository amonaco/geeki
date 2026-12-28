# Geeki

A multi-user wiki for professional teams: pages live in **spaces**, form a **hierarchy**, and are protected by per-space **permissions**. Go API, Vue 3 front end, SQLite storage.

## Run it

Needs Go 1.24+ and Node 22+.

```sh
make install
make run        # builds everything, serves http://localhost:8080
```

The first account you create becomes the site administrator.

For development, run both servers in the background and open http://localhost:5173:

```sh
./manage.sh api start
./manage.sh web start
```

`all` addresses both, and the other actions are `stop`, `restart`, `status` and `logs`. Front-end edits show up immediately; after changing Go code, run `./manage.sh api restart`. To keep the servers in the foreground instead, use `make dev-api` and `make dev-web` in two terminals. `make test` runs the API tests.

## Access rules

| Role in a space | Read and comment | Create, edit, delete pages | Settings, permissions, kaizepting |
|---|---|---|---|
| Viewer | yes | | |
| Editor | yes | yes | |
| Space admin | yes | yes | yes |

- A space can also give every signed-in user view or edit access. The higher of that and a personal grant wins.
- In an **organization**, that access is for its members only, and organization admins administer all of its spaces.
- Site administrators create organizations and spaces, manage users, and administer every shared space.
- Each user gets a personal space (`~username`). It is private, even from site administrators, until its owner shares it.
- Authors edit and delete their own comments. Space admins can delete any comment, but not edit it.
- A space you cannot see answers 404, the same as one that does not exist.

The rule lives in one function: `effectiveRole` in `backend/internal/store/spaces.go`.

## Configuration

| Variable | Default | Meaning |
|---|---|---|
| `GEEKI_ADDR` | `127.0.0.1:8080` | Listen address |
| `GEEKI_DB` | `data/geeki.db` | SQLite file |
| `GEEKI_WEB_DIR` | none | Built front end to serve (`frontend/dist`) |
| `GEEKI_SIGNUP` | `true` | Allow self-service sign-up |
| `GEEKI_URL` | none (`manage.sh`: `http://localhost:5173`) | Where people open Geeki, needed for Google login |
| `GEEKI_GOOGLE_CLIENT_ID`, `GEEKI_GOOGLE_CLIENT_SECRET` | none | Turn on Google login, for people who already have an account |
| `GEEKI_SECURE_COOKIE` | `false` | Set to `true` when served over HTTPS |

`manage.sh` also reads these from a `.env` file, the right place for secrets: copy `.env.example`, which explains how to set up Google login.

## API

JSON over HTTP, authenticated by an HttpOnly session cookie. Errors are `{"error": "message"}`.

| Endpoint | Purpose | Who |
|---|---|---|
| `GET /api/config` | Is sign-up open, is this the first run | anyone |
| `POST /api/auth/register`, `/login`, `/logout` | Sessions | anyone |
| `GET /api/auth/captcha` | A small sum to solve, for sign-up and for login after wrong passwords | anyone |
| `GET /api/auth/google`, `/callback` | Log in with Google, when set up | anyone |
| `GET, PATCH /api/me`, `POST /api/me/password` | Own profile | signed in |
| `GET /api/users?q=`, `GET /api/users/{username}` | Find people, public profile | signed in |
| `GET, POST /api/admin/users`, `GET, PATCH /api/admin/users/{id}` | Manage users, edit any account detail, set a password | site admin |
| `POST /api/admin/users/import` | Create users from a CSV file: all of them, or none if a row has a problem | site admin |
| `GET, POST /api/organizations`, `GET, PATCH, DELETE /api/organizations/{org}` | Organizations | signed in; create and delete: site admin; edit: organization admin |
| `GET /api/organizations/{org}/members`, `PUT, DELETE .../{userID}` | Members of an organization | organization admin |
| `/api/organizations/{org}/spaces...` | The same as `/api/spaces...` below, for the spaces of an organization | create: organization admin |
| `GET /api/spaces` | Spaces you can see | signed in |
| `POST /api/spaces` | Create a space | site admin |
| `GET /api/spaces/{key}` | Space details | viewer |
| `PATCH /api/spaces/{key}` | Edit details and default access; send `organization` to move it (site admin) | space admin |
| `DELETE /api/spaces/{key}` | Delete a shared space and all its pages, permanently | space admin |
| `GET /api/spaces/{key}/permissions`, `PUT, DELETE .../{userID}` | Permissions | space admin |
| `GET /api/tree/{path}` | Read a node: `/` lists organizations and spaces, an organization lists its spaces, a space or page lists what is inside it. `?recursive` lists everything below | viewer |
| `GET /api/tree/{path}?history`, `?version=N` | A page's versions, or one of them | viewer |
| `POST /api/tree/{path}` | Create a page inside this space or page | editor |
| `PUT /api/tree/{path}` | Edit a page; send `parent` (a path) to move it | editor |
| `DELETE /api/tree/{path}` | Delete a page; its subpages move up a level | editor |
| `GET /api/pages/{id}` | A page by its permanent number | viewer |
| `GET /api/comments/{path}` | Comments on a page, or on all pages of a space. `?kaizen` lists only the kaizen ones | viewer |
| `POST /api/comments/{path}` | Comment on a page | viewer |
| `PATCH /api/comments/{id}` | Edit a comment, or kaizept it (`kaizepted`: `true` or `false`) | edit: author; kaizept: space admin |
| `DELETE /api/comments/{id}` | Delete a comment | author, space admin |

`PUT` must send the `version` that was loaded; a stale version gets a 409 instead of overwriting someone else's edit.

## Comments and kaizenments

All comments are open, and kaizenments are moderated. Both appear at once for everyone who can read the page. They are the same object, for two different needs: a **comment** says something, and a **kaizenment** also signals a need for change. Marking a comment as kaizen makes it a kaizenment, which is **pending** until a space admin accepts it. Then it is **kaizepted**. The comments of a page or a whole space can be filtered by that mark. Every user has a count of the kaizenments they left and how many were kaizepted, on their profile and in the user list. Kaizepting your own does not count.

There is one `Comment` type and one table for both, on purpose: a class that inherits from it would be overkill. `kaizen` means "this is a kaizenment".

## Limits on attempts

- **Login:** after 3 wrong passwords for an account you also have to solve a sum, such as `(5 * 3) - 1`. After 10 in 15 minutes the account is blocked until the 15 minutes are over. One network address can fail 50 times.
- **Sign-up:** always asks for a sum, except for the first account. 20 an hour from one network address.

The counts are kept in memory, so restarting the API clears them. Behind a proxy on the same machine, make sure it adds `X-Forwarded-For`. The code is in `backend/internal/api/guard.go`.

## Everything is a path

Geeki is one tree, like a filesystem. The browser and the API use the same paths:

```
/                          the root, lists organizations and spaces
/ops                       a space
/ops/guides                a page
/ops/guides/deploying      a subpage

/acme                      an organization
/acme/ops                  a space in it
/acme/ops/guides           a page in that space
```

Organizations are optional. Without any, the root is the organization and the app does not mention them.

- Paths are lower case. A page's name comes from its title, and is unique within its parent, not across the space.
- Actions are never part of a path, so no page name can clash with one: `/ops/guides?action=edit`, `new`, `history`, `comments` or `settings`, and `?version=3&from=1`.
- After a page is renamed or moved, or a space changes organization, the old path still leads there unless something new has taken the name. Page numbers never change, and `/spaces/OPS/pages/12` addresses still work.
- Databases from before paths or organizations are upgraded when the API starts.

## Layout

```
backend/cmd/geeki        server entry point
backend/internal/api     HTTP handlers, validation, authorization, tests
backend/internal/store   SQLite schema and queries, access rule
frontend/src             Vue app (views, components, API client)
```

## Design decisions

- **English only (for the time being).** Geeki is for developers and professional teams, and programming languages, tools and their documentation already use English. It also keeps one source of truth: in a multi-language wiki, each language becomes a separate page, and they end up saying different things.
- **Everything is a path.** Spaces and pages form one tree, like a Unix filesystem, and the browser and the API share the same addresses.
- **Organizations are optional.** A single team never has to think about them: the root is its organization.
- **Permissions belong to a space.** There is one place to look to know who can read something.

## Still open

No self-service password reset or email verification; no versioned database migrations; permissions go to individual users, not groups.

## Database: SQLite now, Postgres later

SQLite is the choice for the PoC, with Postgres as a likely later step. All SQL stays in `backend/internal/store`, and handlers only see its Go methods and errors. A move would touch:

- **Concurrency (the one to be careful with).** SQLite runs write transactions one at a time, and several checks rely on it: the first account becoming admin, keeping at least one active admin, and preventing cycles and duplicate names in the page tree. Postgres needs serializable transactions with retries, or explicit locks, for these.
- **Case-insensitive matching.** `COLLATE NOCASE` columns become `citext` or `lower()` indexes, and `LIKE` in user search becomes `ILIKE`.
- **Syntax.** `?` placeholders become `$1`, `LastInsertId` becomes `RETURNING id`, and 0/1 flags become `BOOLEAN`.
- **Error mapping.** `mapErr` recognises unique violations by SQLite's message text; Postgres reports a code and constraint name.
- **Setup and data.** `Open`, `schema.sql`, `migrate.go` (SQLite only, can be dropped), versioned migrations, and a one-off copy of existing data.
