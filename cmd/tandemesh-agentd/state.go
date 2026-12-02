package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// agentdState remembers the machine token each plane issued, so a restart
// registers again without a join token: the one in an install command is
// single use.
type agentdState struct {
	Planes map[string]string `json:"planes"` // plane URL -> machine token
}

func defaultStatePath() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		return ""
	}
	return filepath.Join(dir, "tandemesh", "agentd.json")
}

func loadState(path string) agentdState {
	st := agentdState{Planes: map[string]string{}}
	if path == "" {
		return st
	}
	if raw, err := os.ReadFile(path); err == nil {
		_ = json.Unmarshal(raw, &st) // A damaged file only costs a fresh join.
	}
	if st.Planes == nil {
		st.Planes = map[string]string{}
	}
	return st
}

func saveMachineToken(path, plane, token string) error {
	if path == "" {
		return nil
	}
	st := loadState(path)
	st.Planes[planeKey(plane)] = token
	raw, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	// The token lets anyone act as this machine.
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, raw, 0o600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

func planeKey(plane string) string { return strings.TrimRight(plane, "/") }

// errRejected is a plane refusing the credentials; retrying cannot help.
var errRejected = errors.New("rejected")

type registerFunc func(token string) (*machine, error)

// registerWithState registers with the saved machine token if there is
// one, else with the join token, and keeps retrying while the plane is
// unreachable: a machine service starts at boot, often before the network.
func registerWithState(statePath, plane, joinToken string, reg registerFunc, wait func(time.Duration), logf func(string, ...any)) (*machine, error) {
	saved := loadState(statePath).Planes[planeKey(plane)]
	delay := time.Second
	for {
		var m *machine
		var err error
		if saved != "" {
			if m, err = reg(saved); errors.Is(err, errRejected) {
				logf("saved machine token rejected; joining again")
				saved = ""
				m, err = reg(joinToken)
			}
		} else {
			m, err = reg(joinToken)
		}
		if err == nil {
			if m.Token == "" {
				return nil, errors.New("plane returned no machine token")
			}
			if serr := saveMachineToken(statePath, plane, m.Token); serr != nil {
				logf("save machine token: %v", serr)
			}
			return m, nil
		}
		if errors.Is(err, errRejected) {
			return nil, fmt.Errorf("the plane rejected the join token; run the connect command again: %w", err)
		}
		logf("plane unreachable, retrying in %s: %v", delay, err)
		wait(delay)
		delay = min(delay*2, time.Minute)
	}
}

func registerStatus(status int, body []byte) error {
	if status == http.StatusUnauthorized || status == http.StatusForbidden {
		return fmt.Errorf("%w: status %d: %s", errRejected, status, body)
	}
	return fmt.Errorf("status %d: %s", status, body)
}
