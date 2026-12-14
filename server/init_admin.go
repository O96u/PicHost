package main

import (
 "context"
 "encoding/json"
 "errors"
 "io"
 "os"
 "strings"
)

// First installation only; the password is received on stdin and never stored
// outside the existing password hash. Retained accounts are never overwritten.
func initializeAdmin(dir string, input io.Reader) error {
 var b authBody
 d := json.NewDecoder(io.LimitReader(input, 8193))
 if err := d.Decode(&b); err != nil { return errors.New("Invalid administrator input") }
 if err := d.Decode(new(any)); err != io.EOF { return errors.New("Invalid administrator input") }
 a, err := newApp(dir)
 if err != nil { return err }
 defer a.db.Close()
 var count int
 if err = a.db.QueryRow("SELECT COUNT(*) FROM users").Scan(&count); err != nil { return err }
 if count > 0 { return nil }
 b.Username = strings.TrimSpace(b.Username)
 if !usernamePattern.MatchString(b.Username) || !validPassword(b.Password) {
  return errors.New("Username or password is invalid")
 }
 if err = validateDomains(b.SiteBaseURL,b.ImageBaseURL,b.DomainSeparation); err != nil { return err }
 hash, err := passwordHash(b.Password)
 if err != nil { return err }
 tx, err := a.db.BeginTx(context.Background(), nil)
 if err != nil { return err }
 defer tx.Rollback()
 if err = tx.QueryRow("SELECT COUNT(*) FROM users").Scan(&count); err != nil { return err }
 if count != 0 { return errors.New("Administrator already initialized concurrently") }
 res, err := tx.Exec("INSERT INTO users(username,password_hash,role) VALUES(?,?,?)",b.Username,hash,"admin")
 if err != nil { return err }
 id, err := res.LastInsertId()
 if err != nil { return err }
 if err = initUserPolicy(tx,id,"admin",nil,""); err != nil { return err }
 if err = writeInitialSettings(tx,b); err != nil { return err }
 return tx.Commit()
}

func initAdminCommand(args []string) error {
 if len(args)!=2 || args[1]=="" { return errors.New("Usage: pichost init-admin DATA_DIRECTORY (JSON credentials on stdin)") }
 return initializeAdmin(args[1],os.Stdin)
}
