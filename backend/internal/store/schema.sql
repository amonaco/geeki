CREATE TABLE IF NOT EXISTS users (
    id            INTEGER PRIMARY KEY,
    username      TEXT NOT NULL UNIQUE COLLATE NOCASE,
    email         TEXT NOT NULL UNIQUE COLLATE NOCASE,
    display_name  TEXT NOT NULL,
    job_title     TEXT NOT NULL DEFAULT '',
    bio           TEXT NOT NULL DEFAULT '',
    password_hash TEXT NOT NULL,
    is_admin      INTEGER NOT NULL DEFAULT 0,
    is_active     INTEGER NOT NULL DEFAULT 1,
    created_at    INTEGER NOT NULL
);

-- Only a hash of the session token is stored, so a leaked database
-- does not hand out live sessions.
CREATE TABLE IF NOT EXISTS sessions (
    token_hash TEXT PRIMARY KEY,
    user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    expires_at INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS sessions_user ON sessions(user_id);

-- The Google account each user logs in with. subject is Google's permanent ID;
-- email addresses can be given to someone else later.
CREATE TABLE IF NOT EXISTS google_accounts (
    subject TEXT PRIMARY KEY,
    user_id INTEGER NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE
);

-- An organization groups spaces: /acme/ops is the space OPS in ACME. Its key
-- shares the root of the tree with spaces that have no organization.
CREATE TABLE IF NOT EXISTS organizations (
    id          INTEGER PRIMARY KEY,
    key         TEXT NOT NULL UNIQUE COLLATE NOCASE,
    name        TEXT NOT NULL,
    description TEXT NOT NULL DEFAULT '',
    created_at  INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS organization_members (
    org_id  INTEGER NOT NULL REFERENCES organizations(id) ON DELETE CASCADE,
    user_id INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role    TEXT NOT NULL CHECK (role IN ('member', 'admin')),
    PRIMARY KEY (org_id, user_id)
);

-- org_id is NULL for spaces at the root. default_role is what every member of
-- the organization gets, or every signed-in user at the root ('' = nobody).
-- owner_id is set only for personal spaces ("My space").
CREATE TABLE IF NOT EXISTS spaces (
    id           INTEGER PRIMARY KEY,
    org_id       INTEGER REFERENCES organizations(id),
    key          TEXT NOT NULL COLLATE NOCASE,
    name         TEXT NOT NULL,
    description  TEXT NOT NULL DEFAULT '',
    default_role TEXT NOT NULL DEFAULT '' CHECK (default_role IN ('', 'viewer', 'editor')),
    owner_id     INTEGER UNIQUE REFERENCES users(id),
    created_at   INTEGER NOT NULL
);

CREATE UNIQUE INDEX IF NOT EXISTS spaces_key ON spaces(COALESCE(org_id, 0), key);

-- Where a space used to be, so old addresses still lead to it after a move.
-- org_id is 0 at the root.
CREATE TABLE IF NOT EXISTS space_aliases (
    org_id   INTEGER NOT NULL,
    key      TEXT NOT NULL COLLATE NOCASE,
    space_id INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    PRIMARY KEY (org_id, key)
);
CREATE INDEX IF NOT EXISTS space_aliases_space ON space_aliases(space_id);

CREATE TABLE IF NOT EXISTS space_permissions (
    space_id INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    user_id  INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    role     TEXT NOT NULL CHECK (role IN ('viewer', 'editor', 'admin')),
    PRIMARY KEY (space_id, user_id)
);

-- Pages form a tree, and slug is a page's name in its path (/ops/guides/deploying).
-- As in a filesystem, names are unique within a parent, not across the space.
CREATE TABLE IF NOT EXISTS pages (
    id         INTEGER PRIMARY KEY,
    space_id   INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    parent_id  INTEGER REFERENCES pages(id),
    slug       TEXT NOT NULL,
    title      TEXT NOT NULL COLLATE NOCASE,
    content    TEXT NOT NULL,
    version    INTEGER NOT NULL DEFAULT 1,
    created_by INTEGER NOT NULL REFERENCES users(id),
    updated_by INTEGER NOT NULL REFERENCES users(id),
    created_at INTEGER NOT NULL,
    updated_at INTEGER NOT NULL
);
CREATE UNIQUE INDEX IF NOT EXISTS pages_slug ON pages(space_id, COALESCE(parent_id, 0), slug);
CREATE INDEX IF NOT EXISTS pages_parent ON pages(parent_id);

-- Where a page used to be, so old addresses still lead to it after a rename or
-- move. A page that now has the name wins. parent_id is 0 at the top of a space.
CREATE TABLE IF NOT EXISTS page_aliases (
    space_id  INTEGER NOT NULL REFERENCES spaces(id) ON DELETE CASCADE,
    parent_id INTEGER NOT NULL,
    slug      TEXT NOT NULL,
    page_id   INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
    PRIMARY KEY (space_id, parent_id, slug)
);
CREATE INDEX IF NOT EXISTS page_aliases_page ON page_aliases(page_id);

-- One row per save, the current version included. Rows are never changed.
CREATE TABLE IF NOT EXISTS page_revisions (
    page_id    INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
    version    INTEGER NOT NULL,
    title      TEXT NOT NULL,
    content    TEXT NOT NULL,
    author_id  INTEGER NOT NULL REFERENCES users(id),
    created_at INTEGER NOT NULL,
    PRIMARY KEY (page_id, version)
);

-- Comments and kaizenments are the same object. A comment says something. One with
-- kaizen set is a kaizenment: it also signals a need for change. It is pending
-- until a space admin accepts it, which is kaizepted.
CREATE TABLE IF NOT EXISTS comments (
    id           INTEGER PRIMARY KEY,
    page_id      INTEGER NOT NULL REFERENCES pages(id) ON DELETE CASCADE,
    author_id    INTEGER NOT NULL REFERENCES users(id),
    content      TEXT NOT NULL,
    kaizen       INTEGER NOT NULL DEFAULT 0,
    kaizepted    INTEGER NOT NULL DEFAULT 0,
    kaizepted_by INTEGER REFERENCES users(id),
    kaizepted_at INTEGER,
    created_at   INTEGER NOT NULL,
    updated_at   INTEGER NOT NULL,
    CHECK (kaizepted = (kaizepted_by IS NOT NULL)),
    CHECK (kaizen OR NOT kaizepted)
);
CREATE INDEX IF NOT EXISTS comments_page ON comments(page_id);
CREATE INDEX IF NOT EXISTS comments_author ON comments(author_id);
