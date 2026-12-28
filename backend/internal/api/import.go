package api

import (
	"bytes"
	"crypto/rand"
	"encoding/csv"
	"errors"
	"fmt"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"geeki/internal/store"
)

const maxImport = 500 // users per file; hashing passwords takes time

// importColumns maps a header, without case, spaces or punctuation, to a field.
var importColumns = map[string]string{
	"username": "username", "email": "email", "password": "password", "jobtitle": "job title",
	"name": "name", "fullname": "name", "displayname": "name",
}

type importProblem struct {
	Line    int    `json:"line"`
	Message string `json:"message"`
}

type importedPassword struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

type importRow struct {
	line     int
	user     *store.User
	password string
}

// adminImportUsers creates the users in a CSV file: all of them, or none if any
// row has a problem. Users without a password get one, returned only this once.
func (s *server) adminImportUsers(w http.ResponseWriter, r *http.Request, _ *store.User) error {
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return &httpError{status: http.StatusRequestEntityTooLarge, msg: "that file is too large"}
		}
		return err
	}
	rows, problems, err := parseImport(data)
	if err != nil {
		return err
	}

	existing, err := s.store.ListUsers(r.Context())
	if err != nil {
		return err
	}
	names, emails := map[string]bool{}, map[string]bool{}
	for _, u := range existing {
		names[strings.ToLower(u.Username)], emails[strings.ToLower(u.Email)] = true, true
	}
	for _, row := range rows {
		name, email := row.user.Username, strings.ToLower(row.user.Email)
		switch {
		case names[name]:
			problems = append(problems, importProblem{row.line, fmt.Sprintf("the username %q is already taken or repeated", name)})
		case emails[email]:
			problems = append(problems, importProblem{row.line, fmt.Sprintf("the email %q is already in use or repeated", email)})
		}
		names[name], emails[email] = true, true
	}
	if len(problems) > 0 {
		slices.SortStableFunc(problems, func(a, b importProblem) int { return a.Line - b.Line })
		return writeJSON(w, http.StatusBadRequest, map[string]any{
			"error": "no users were created, because some rows have problems", "problems": problems,
		})
	}

	passwords := []importedPassword{}
	users := make([]*store.User, len(rows))
	for i, row := range rows {
		if row.password == "" {
			rows[i].password = rand.Text()[:12]
			passwords = append(passwords, importedPassword{row.user.Username, rows[i].password})
		}
		users[i] = row.user
	}
	if err := hashAll(rows); err != nil {
		return err
	}
	if err := s.store.CreateUsers(r.Context(), users); err != nil {
		return err
	}
	return writeJSON(w, http.StatusCreated, map[string]any{"created": len(users), "passwords": passwords})
}

// parseImport reads the rows that are valid on their own and lists the
// problems of the others. It fails if the file as a whole can't be used.
func parseImport(data []byte) ([]importRow, []importProblem, error) {
	data = bytes.TrimPrefix(data, []byte("\ufeff"))
	if !utf8.Valid(data) {
		return nil, nil, badRequest(`the file is not UTF-8 text; in Excel, save it as "CSV UTF-8"`)
	}
	header, _, _ := bytes.Cut(data, []byte("\n"))
	cr := csv.NewReader(bytes.NewReader(data))
	if bytes.Count(header, []byte(";")) > bytes.Count(header, []byte(",")) {
		cr.Comma = ';' // Excel's choice where the comma is the decimal separator
	}
	first, err := cr.Read()
	if err != nil {
		return nil, nil, badRequest("the file is empty or is not CSV")
	}
	column := map[string]int{}
	for i, title := range first {
		key := strings.NewReplacer(" ", "", "_", "", "-", "").Replace(strings.ToLower(title))
		field, ok := importColumns[key]
		if !ok {
			return nil, nil, badRequest(fmt.Sprintf("unknown column %q; use username, email, name, job title and password", title))
		}
		if _, dup := column[field]; dup {
			return nil, nil, badRequest(fmt.Sprintf("there is more than one %s column", field))
		}
		column[field] = i
	}
	for _, field := range []string{"username", "email", "name"} {
		if _, ok := column[field]; !ok {
			return nil, nil, badRequest(fmt.Sprintf("the first line must name the columns, and there is no %s column", field))
		}
	}

	var rows []importRow
	var problems []importProblem
	for {
		record, err := cr.Read()
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, nil, badRequest("could not read the file: " + err.Error())
		}
		if len(rows)+len(problems) == maxImport {
			return nil, nil, badRequest(fmt.Sprintf("a file can have at most %d users", maxImport))
		}
		line, _ := cr.FieldPos(0)
		get := func(field string) string {
			if i, ok := column[field]; ok {
				return record[i]
			}
			return ""
		}
		row := importRow{line, &store.User{Email: get("email"), DisplayName: get("name"), JobTitle: get("job title")}, get("password")}
		row.user.Username, err = cleanUsername(get("username"))
		if err == nil {
			err = cleanProfile(row.user)
		}
		if err == nil && row.password != "" {
			err = checkPassword(row.password)
		}
		if err != nil {
			problems = append(problems, importProblem{line, err.Error()})
			continue
		}
		rows = append(rows, row)
	}
	if len(rows)+len(problems) == 0 {
		return nil, nil, badRequest("there are no users in the file, only the column names")
	}
	return rows, problems, nil
}

// hashAll hashes the passwords on all cores: bcrypt is slow on purpose.
func hashAll(rows []importRow) error {
	errs := make([]error, len(rows))
	slots := make(chan struct{}, runtime.NumCPU())
	var wg sync.WaitGroup
	for i, row := range rows {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			row.user.PasswordHash, errs[i] = hashPassword(row.password)
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}
