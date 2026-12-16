// Package audit provides an append-only, in-memory audit trail.
//
// The hash chain detects modification or reordering of entries returned by this
// process. This implementation is not durable: entries are lost on restart and
// must not be represented as a production persistence mechanism.
package audit

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"strings"
	"sync"
	"time"
)

var (
	ErrInvalidEvent       = errors.New("audit event requires actor, action, resource, and outcome")
	ErrSequenceExhausted  = errors.New("audit sequence space exhausted")
	ErrIntegrityViolation = errors.New("audit chain integrity violation")
)

// Event describes a security- or business-relevant action.
type Event struct {
	Timestamp time.Time `json:"timestamp"`
	Actor     string    `json:"actor"`
	Action    string    `json:"action"`
	Resource  string    `json:"resource"`
	Outcome   string    `json:"outcome"`
	RequestID string    `json:"request_id,omitempty"`
}

// Entry is an immutable snapshot of one event in the audit hash chain.
type Entry struct {
	Sequence     uint64 `json:"sequence"`
	Event        Event  `json:"event"`
	PreviousHash string `json:"previous_hash"`
	Hash         string `json:"hash"`
}

// Service appends events to a process-local, hash-chained audit trail.
// Its zero value is ready for use.
type Service struct {
	mu      sync.RWMutex
	entries []Entry
}

// NewService constructs an empty in-memory audit trail.
func NewService() *Service { return &Service{} }

// Append validates and appends an event, returning its immutable entry.
func (s *Service) Append(event Event) (Entry, error) {
	if s == nil {
		return Entry{}, errors.New("audit service is unavailable")
	}
	event.Actor = strings.TrimSpace(event.Actor)
	event.Action = strings.TrimSpace(event.Action)
	event.Resource = strings.TrimSpace(event.Resource)
	event.Outcome = strings.TrimSpace(event.Outcome)
	event.RequestID = strings.TrimSpace(event.RequestID)
	if event.Actor == "" || event.Action == "" || event.Resource == "" || event.Outcome == "" {
		return Entry{}, ErrInvalidEvent
	}
	if event.Timestamp.IsZero() {
		event.Timestamp = time.Now().UTC()
	} else {
		event.Timestamp = event.Timestamp.UTC()
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if uint64(len(s.entries)) == math.MaxUint64 {
		return Entry{}, ErrSequenceExhausted
	}
	entry := Entry{Sequence: uint64(len(s.entries)) + 1, Event: event}
	if len(s.entries) > 0 {
		entry.PreviousHash = s.entries[len(s.entries)-1].Hash
	}
	hash, err := calculateHash(entry)
	if err != nil {
		return Entry{}, fmt.Errorf("calculate audit entry hash: %w", err)
	}
	entry.Hash = hash
	s.entries = append(s.entries, entry)
	return entry, nil
}

// Entries returns a snapshot; callers cannot mutate the stored chain.
func (s *Service) Entries() []Entry {
	if s == nil {
		return nil
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return append([]Entry(nil), s.entries...)
}

// Verify checks sequence continuity, previous-hash links, and entry hashes.
func (s *Service) Verify() error {
	if s == nil {
		return errors.New("audit service is unavailable")
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	previousHash := ""
	for i, entry := range s.entries {
		if entry.Sequence != uint64(i)+1 || entry.PreviousHash != previousHash {
			return fmt.Errorf("%w: sequence or previous hash mismatch at entry %d", ErrIntegrityViolation, i+1)
		}
		expected, err := calculateHash(Entry{
			Sequence: entry.Sequence, Event: entry.Event, PreviousHash: entry.PreviousHash,
		})
		if err != nil {
			return fmt.Errorf("calculate audit entry hash: %w", err)
		}
		if entry.Hash != expected {
			return fmt.Errorf("%w: hash mismatch at entry %d", ErrIntegrityViolation, i+1)
		}
		previousHash = entry.Hash
	}
	return nil
}

func calculateHash(entry Entry) (string, error) {
	payload := struct {
		Sequence     uint64 `json:"sequence"`
		Event        Event  `json:"event"`
		PreviousHash string `json:"previous_hash"`
	}{entry.Sequence, entry.Event, entry.PreviousHash}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(encoded)
	return hex.EncodeToString(sum[:]), nil
}
