package oracle

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"

	"mytoolkit/internal/secrets"
)

// Conn is a saved connection. The password is encrypted for this Windows user
// and is never sent to the window.
type Conn struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Host     string `json:"host"`
	Port     int    `json:"port"`
	SID      string `json:"sid,omitempty"`
	Service  string `json:"service,omitempty"`
	User     string `json:"user"`
	Role     string `json:"role,omitempty"` // SYSDBA or SYSOPER
	Color    string `json:"color,omitempty"`
	ReadOnly bool   `json:"readOnly,omitempty"`
	Password string `json:"password,omitempty"`
}

// Store is the list of saved connections.
type Store struct {
	mu   sync.Mutex
	file string
	list []Conn
}

func OpenStore(file string) (*Store, error) {
	s := &Store{file: file}
	b, err := os.ReadFile(file)
	if errors.Is(err, os.ErrNotExist) {
		return s, nil
	}
	if err == nil {
		err = json.Unmarshal(b, &s.list)
	}
	if err != nil {
		return s, fmt.Errorf("the saved database connections could not be read: %w", err)
	}
	return s, nil
}

func (s *Store) save() error {
	b, err := json.MarshalIndent(s.list, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(s.file), 0o755); err != nil {
		return err
	}
	tmp := s.file + ".tmp"
	if err := os.WriteFile(tmp, b, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, s.file)
}

// List gives the connections without passwords; Password says "saved" when there is one.
func (s *Store) List() []Conn {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := slices.Clone(s.list)
	for i := range out {
		if out[i].Password != "" {
			out[i].Password = "saved"
		}
	}
	slices.SortFunc(out, func(a, b Conn) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	if out == nil {
		out = []Conn{}
	}
	return out
}

func (s *Store) Get(id string) (Conn, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.list {
		if c.ID == id {
			return c, nil
		}
	}
	return Conn{}, errors.New("this connection was deleted")
}

// Save adds or changes a connection. Password "saved" keeps the stored one,
// and an empty one forgets it.
func (s *Store) Save(c Conn) (string, error) {
	c.Name, c.Host, c.User = strings.TrimSpace(c.Name), strings.TrimSpace(c.Host), strings.TrimSpace(c.User)
	c.SID, c.Service = strings.TrimSpace(c.SID), strings.TrimSpace(c.Service)
	switch {
	case c.Name == "":
		return "", errors.New("enter a name for the connection")
	case c.Host == "":
		return "", errors.New("enter the host")
	case c.Port < 1 || c.Port > 65535:
		return "", errors.New("the port must be between 1 and 65535")
	case (c.SID == "") == (c.Service == ""):
		return "", errors.New("enter either a SID or a service name")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	i := slices.IndexFunc(s.list, func(o Conn) bool { return o.ID == c.ID && c.ID != "" })
	if c.Password == "saved" {
		c.Password = ""
		if i >= 0 {
			c.Password = s.list[i].Password
		}
	} else {
		p, err := secrets.ProtectAlways(c.Password)
		if err != nil {
			return "", err
		}
		c.Password = p
	}
	if i >= 0 {
		s.list[i] = c
	} else {
		c.ID = newID()
		s.list = append(s.list, c)
	}
	return c.ID, s.save()
}

func (s *Store) SetPassword(id, pw string) error {
	p, err := secrets.ProtectAlways(pw)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.list {
		if s.list[i].ID == id {
			s.list[i].Password = p
			return s.save()
		}
	}
	return errors.New("this connection was deleted")
}

func (s *Store) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = slices.DeleteFunc(s.list, func(c Conn) bool { return c.ID == id })
	return s.save()
}

func newID() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

var asRole = regexp.MustCompile(`(?i)^(.*?)\s+as\s+(sysdba|sysoper)$`)

// SQLDeveloperFile finds the newest connection file of SQL Developer.
func SQLDeveloperFile() string {
	fs, _ := filepath.Glob(filepath.Join(os.Getenv("APPDATA"), "SQL Developer", "system*", "o.jdeveloper.db.connection*", "connections.json"))
	best, when := "", int64(0)
	for _, f := range fs {
		if st, err := os.Stat(f); err == nil && st.ModTime().UnixNano() > when {
			best, when = f, st.ModTime().UnixNano()
		}
	}
	return best
}

// ReadSQLDeveloper reads the connections of SQL Developer. Its passwords are
// not read: the file's password field is not even decoded.
func ReadSQLDeveloper(file string) (conns []Conn, notes []string, err error) {
	b, err := os.ReadFile(file)
	if err != nil {
		return nil, nil, err
	}
	var doc struct {
		Connections []struct {
			Name string `json:"name"`
			Info struct {
				Host    string          `json:"hostname"`
				Port    json.RawMessage `json:"port"`
				SID     string          `json:"sid"`
				Service string          `json:"serviceName"`
				User    string          `json:"user"`
				Role    string          `json:"role"`
				Kind    string          `json:"OracleConnectionType"`
				DB      string          `json:"RaptorConnectionType"`
			} `json:"info"`
		} `json:"connections"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return nil, nil, fmt.Errorf("the SQL Developer file could not be read: %w", err)
	}
	for _, c := range doc.Connections {
		i := c.Info
		port, _ := strconv.Atoi(strings.Trim(string(i.Port), `"`))
		n := Conn{Name: c.Name, Host: i.Host, Port: port, SID: i.SID, Service: i.Service, User: i.User, Role: strings.ToUpper(i.Role)}
		if m := asRole.FindStringSubmatch(n.User); m != nil {
			n.User, n.Role = m[1], strings.ToUpper(m[2])
		}
		if n.SID != "" && n.Service != "" {
			n.SID = ""
		}
		switch {
		case i.DB != "" && i.DB != "Oracle":
			notes = append(notes, fmt.Sprintf("%s is a %s connection, only Oracle is supported", c.Name, i.DB))
		case i.Kind != "" && i.Kind != "BASIC":
			notes = append(notes, fmt.Sprintf("%s uses the connection type %s, only Basic is supported", c.Name, i.Kind))
		case n.Host == "" || port == 0 || n.SID == "" && n.Service == "":
			notes = append(notes, c.Name+" has no complete address")
		default:
			conns = append(conns, n)
		}
	}
	return conns, notes, nil
}

// Import adds the connections that are not in the list yet.
func (s *Store) Import(cs []Conn) (added int, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range cs {
		same := func(o Conn) bool {
			return strings.EqualFold(o.Name, c.Name) && strings.EqualFold(o.Host, c.Host) && o.Port == c.Port && strings.EqualFold(o.User, c.User) && strings.EqualFold(o.SID+o.Service, c.SID+c.Service)
		}
		if slices.ContainsFunc(s.list, same) {
			continue
		}
		c.ID, c.Password = newID(), ""
		s.list = append(s.list, c)
		added++
	}
	return added, s.save()
}
