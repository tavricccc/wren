package usage

import (
	"cmp"
	"crypto/ecdh"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"time"

	"golang.org/x/sys/windows"
)

// The engine tells neither its identity key nor the whole keys of the
// devices given access, so the group reads them from the engine's store.
// It only reads: changes go through the engine.

type engineState struct {
	Schema          int    `json:"schema"`
	IdentityPrivate string `json:"identityPrivate"`
	Config          struct {
		Host    string `json:"bindHost"`
		Port    int    `json:"bindPort"`
		Name    string `json:"nodeLabel"`
		Sharing bool   `json:"sharingEnabled"`
	} `json:"config"`
	Grants []struct {
		ID        string `json:"grantId"`
		Initiator string `json:"initiatorStatic"`
		engineAccess
	} `json:"grants"`
}

type enginePeers struct {
	Peers []struct {
		Responder string `json:"responderStatic"`
		Initiator string `json:"initiatorStatic"`
		Host      string `json:"host"`
		Port      int    `json:"port"`
		engineAccess
	} `json:"peers"`
}

type engineAccess struct {
	State     string `json:"state"`
	CreatedAt int64  `json:"createdAt"` // ms
	ExpiresAt int64  `json:"expiresAt"`
}

func (a engineAccess) active() bool {
	return a.State == "active" && a.ExpiresAt > time.Now().UnixMilli()
}

// engineSelf reads this PC's identity and links from the engine's store.
func engineSelf() (groupSelf, error) {
	dir, err := windows.KnownFolderPath(windows.FOLDERID_LocalAppData, 0)
	if err != nil {
		return groupSelf{}, err
	}
	return readEngineSelf(filepath.Join(dir, "Nyanako", "Syrtis Agent"))
}

func readEngineSelf(dir string) (groupSelf, error) {
	var st engineState
	if err := readStore(filepath.Join(dir, "state.json"), &st); err != nil {
		return groupSelf{}, err
	}
	var peers enginePeers
	if err := readStore(filepath.Join(dir, "peers.json"), &peers); err != nil && !errors.Is(err, os.ErrNotExist) {
		return groupSelf{}, err
	}
	b, err := hex.DecodeString(st.IdentityPrivate)
	if err != nil {
		return groupSelf{}, errors.New("the identity cannot be read") // without the key in it
	}
	private, err := ecdh.X25519().NewPrivateKey(b)
	if err != nil {
		return groupSelf{}, errors.New("the identity cannot be read")
	}
	host, _ := os.Hostname()
	self := groupSelf{Private: private, Name: cmp.Or(st.Config.Name, host)}
	if st.Config.Sharing {
		self.Host, self.Port = st.Config.Host, st.Config.Port
	}
	me := hex.EncodeToString(private.PublicKey().Bytes())
	for _, g := range st.Grants {
		if g.active() && validKey(g.Initiator) {
			self.Links = append(self.Links, groupLink{Key: g.Initiator, At: g.CreatedAt, Grant: g.ID})
		}
	}
	for _, p := range peers.Peers {
		if p.active() && p.Initiator == me && validKey(p.Responder) {
			self.Links = append(self.Links, groupLink{Key: p.Responder, At: p.CreatedAt, Host: p.Host, Port: p.Port})
		}
	}
	return self, nil
}

// readStore reads a file the engine may be replacing.
func readStore(path string, v any) error {
	var err error
	for range 3 {
		var b []byte
		if b, err = os.ReadFile(path); err == nil {
			if json.Unmarshal(b, v) == nil {
				return nil
			}
			err = errors.New(filepath.Base(path) + " cannot be read") // its text holds secrets
		}
		if errors.Is(err, os.ErrNotExist) {
			return err
		}
		time.Sleep(50 * time.Millisecond)
	}
	return err
}
