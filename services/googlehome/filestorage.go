package googlehome

import (
	"encoding/gob"
	"log"
	"os"
	"sync"

	"github.com/RangelReale/osin"
)

func init() {
	gob.Register(map[string]interface{}{})
	gob.Register(&osin.DefaultClient{})
	gob.Register(osin.AuthorizeData{})
	gob.Register(osin.AccessData{})
}

type FileStorage struct {
	mu        sync.Mutex // guards the maps below
	clients   map[string]osin.Client
	Authorize map[string]*osin.AuthorizeData
	Access    map[string]*osin.AccessData
	Refresh   map[string]string
}

func NewFileStorage() *FileStorage {
	r := &FileStorage{
		clients:   make(map[string]osin.Client),
		Authorize: make(map[string]*osin.AuthorizeData),
		Access:    make(map[string]*osin.AccessData),
		Refresh:   make(map[string]string),
	}

	return r
}

func (s *FileStorage) Clone() osin.Storage {
	return s
}

func (s *FileStorage) Close() {
}

func (s *FileStorage) GetClient(id string) (osin.Client, error) {
	log.Printf("GetClient: %s\n", id)
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.clients[id]; ok {
		return c, nil
	}
	return nil, osin.ErrNotFound
}

func (s *FileStorage) SetClient(id string, client osin.Client) error {
	log.Printf("SetClient: %s\n", id)
	s.mu.Lock()
	defer s.mu.Unlock()
	s.clients[id] = client
	return nil
}

func (s *FileStorage) SaveAuthorize(data *osin.AuthorizeData) error {
	log.Println("SaveAuthorize")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Authorize[data.Code] = data
	s.persist()
	return nil
}

func (s *FileStorage) LoadAuthorize(code string) (*osin.AuthorizeData, error) {
	log.Println("LoadAuthorize")
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.Authorize[code]; ok {
		return d, nil
	}
	return nil, osin.ErrNotFound
}

func (s *FileStorage) RemoveAuthorize(code string) error {
	log.Println("RemoveAuthorize")
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.Authorize, code)
	s.persist()
	return nil
}

func (s *FileStorage) SaveAccess(data *osin.AccessData) error {
	log.Println("SaveAccess")
	s.mu.Lock()
	defer s.mu.Unlock()
	s.Access[data.AccessToken] = data
	if data.RefreshToken != "" {
		s.Refresh[data.RefreshToken] = data.AccessToken
	}
	s.persist()
	return nil
}

func (s *FileStorage) LoadAccess(code string) (*osin.AccessData, error) {
	log.Println("LoadAccess")
	s.mu.Lock()
	defer s.mu.Unlock()
	if d, ok := s.Access[code]; ok {
		return d, nil
	}
	return nil, osin.ErrNotFound
}

func (s *FileStorage) RemoveAccess(code string) error {
	log.Println("RemoveAccess")
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.Access, code)
	s.persist()
	return nil
}

func (s *FileStorage) LoadRefresh(code string) (*osin.AccessData, error) {
	log.Println("LoadRefresh")
	s.mu.Lock()
	d, ok := s.Refresh[code]
	s.mu.Unlock()
	if ok {
		return s.LoadAccess(d)
	}
	return nil, osin.ErrNotFound
}

func (s *FileStorage) RemoveRefresh(code string) error {
	log.Println("RemoveRefresh")
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.Refresh, code)
	s.persist()
	return nil
}

func (s *FileStorage) Persist() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.persist()
}

// persist writes the tokens to disk. s.mu must be held.
func (s *FileStorage) persist() {
	w, err := os.Create("oauth.data")
	if err != nil {
		log.Printf("Error persisting: %s", err)
		return
	}
	defer w.Close()
	if err := gob.NewEncoder(w).Encode(s); err != nil {
		log.Printf("Error persisting: %s", err)
		return
	}
	return
}

func (s *FileStorage) Restore() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	r, err := os.Open("oauth.data")
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer r.Close()
	if err := gob.NewDecoder(r).Decode(s); err != nil {
		return err
	}
	return nil
}
