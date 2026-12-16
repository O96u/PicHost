package main

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

// Offline, local OS-authorized recovery only. Never create a database,
// elevate a normal user, or create a replacement administrator.
func resetAdminCommand(args []string) error {
	if len(args) != 2 || args[1] == "" {
		return errors.New("Usage: pichost reset-admin DATA_DIRECTORY (JSON credentials on stdin; stop service first)")
	}
	return resetAdmin(args[1], os.Stdin)
}

func resetAdmin(dir string, input io.Reader) error {
	return recoverAdministrator(dir,input,false)
}

func resetFnosAdminCommand(args []string) error {
	if len(args)!=2 || args[1]=="" { return errors.New("Usage: pichost reset-fnos-admin DATA_DIRECTORY (stop service first)") }
	return recoverAdministrator(args[1],nil,true)
}

func recoverAdministrator(dir string, input io.Reader, fnos bool) error {
	var b struct {
		Username string
		NewUsername string
		Password string
	}
	if fnos {
		b.Password = fnosRecoveryPassword
	} else {
		d := json.NewDecoder(io.LimitReader(input, 8193))
	d.DisallowUnknownFields()
	if err := d.Decode(&b); err != nil {
		return errors.New("Invalid administrator recovery input")
	}
	if err := d.Decode(new(any)); err != io.EOF {
		return errors.New("Invalid administrator recovery input")
	}
	b.Username = strings.TrimSpace(b.Username)
	b.NewUsername = strings.TrimSpace(b.NewUsername)
	if !validPassword(b.Password) || (b.NewUsername != "" && !usernamePattern.MatchString(b.NewUsername)) {
		return errors.New("Invalid new administrator credentials")
	}
	}
	dir, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	st, err := os.Lstat(dir)
	if err != nil || !st.IsDir() {
		return errors.New("Specify the existing active data directory")
	}
	ok, err := existingCurrent(dir)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("No existing current database; no changes made")
	}
	if nested, err := existingCurrent(filepath.Join(dir, "current")); err != nil || nested {
		return errors.New("Conflicting data layouts; specify the active data directory")
	}
	hash, err := passwordHash(b.Password)
	if err != nil {
		return err
	}
	if fnos { hash = fnosRecoveryHash(hash) }
	u := url.URL{Scheme: "file", Path: filepath.ToSlash(filepath.Join(dir, "pichost-v2.db")), RawQuery: "mode=rw"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)
	if _, err = db.Exec("PRAGMA foreign_keys=ON"); err != nil {
		return err
	}
	tx, err := db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var id int64
	var name string
	if fnos {
		err = tx.QueryRow("SELECT id,username FROM users WHERE id=1 AND role='admin'").Scan(&id,&name)
	} else if b.Username == "" {
		var count int
		if err = tx.QueryRow("SELECT COUNT(*) FROM users WHERE role='admin'").Scan(&count); err != nil {
			return err
		}
		if count != 1 {
			return errors.New("Specify the existing administrator username when there is not exactly one administrator")
		}
		err = tx.QueryRow("SELECT id,username FROM users WHERE role='admin'").Scan(&id, &name)
	} else {
		err = tx.QueryRow("SELECT id,username FROM users WHERE role='admin' AND username=?", b.Username).Scan(&id, &name)
	}
	if err != nil {
		return errors.New("Existing administrator not found")
	}
	if b.NewUsername != "" {
		name = b.NewUsername
	}
	res, err := tx.Exec("UPDATE users SET username=?,password_hash=? WHERE id=? AND role='admin'", name, hash, id)
	if err != nil {
		return errors.New("Administrator update failed; username may already exist")
	}
	if n, err := res.RowsAffected(); err != nil || n != 1 {
		return errors.New("Administrator update failed")
	}
	// Keep ownership, roles and policy settings; re-enable only this admin.
	if _, err = tx.Exec("UPDATE user_policies SET disabled=0 WHERE user_id=?", id); err != nil {
		return err
	}
	for _, q := range []string{
		"DELETE FROM sessions WHERE user_id=?",
		"DELETE FROM tokens WHERE user_id=?",
	} {
		if _, err = tx.Exec(q, id); err != nil {
			return err
		}
	}
	if err = tx.Commit(); err != nil {
		return err
	}
	fmt.Println("Administrator recovered; previous sessions and API tokens revoked.")
	return nil
}
