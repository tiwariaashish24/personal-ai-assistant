package engine

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"
)

const memoryBackupSchemaVersion = 5
const memoryBackupPBKDF2Iterations = 120000

type MemoryBackupPayload struct {
	SchemaVersion int                  `json:"schemaVersion"`
	ExportedAt    time.Time            `json:"exportedAt"`
	SHA256        string               `json:"sha256"`
	Nodes         []MemoryNode         `json:"nodes"`
	Edges         []MemoryEdge         `json:"edges"`
	Episodes      []MemoryEpisode      `json:"episodes"`
	Routines      []MemoryRoutine      `json:"routines"`
	Settings      MemorySettings       `json:"settings"`
	Proactive     ProactiveSettings    `json:"proactiveSettings"`
}

type EncryptedMemoryBackup struct {
	SchemaVersion int    `json:"schemaVersion"`
	Algorithm     string `json:"algorithm"`
	KDF           string `json:"kdf"`
	Iterations    int    `json:"iterations"`
	Salt          string `json:"salt"`
	Nonce         string `json:"nonce"`
	Ciphertext    string `json:"ciphertext"`
	SHA256        string `json:"sha256"`
}

func computeBackupDigest(p *MemoryBackupPayload) (string, error) {
	clone := *p
	clone.SHA256 = ""
	raw, err := json.Marshal(clone)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

// ExportEncryptedBackup exports personal memory (nodes, edges, episodes, routines,
// settings) encrypted with AES-256-GCM + PBKDF2-HMAC-SHA256. Credentials are scrubbed
// and never exported.
func (s *MemoryGraphStore) ExportEncryptedBackup(ctx context.Context, passphrase string) (EncryptedMemoryBackup, error) {
	if s == nil || s.db == nil {
		return EncryptedMemoryBackup{}, errors.New("memory graph is unavailable")
	}
	if len(passphrase) < 8 {
		return EncryptedMemoryBackup{}, errors.New("backup passphrase must be at least 8 characters")
	}
	g, err := s.Graph(ctx, "", 500)
	if err != nil {
		return EncryptedMemoryBackup{}, err
	}
	cleanNodes := make([]MemoryNode, 0, len(g.Nodes))
	for _, n := range g.Nodes {
		if isCredentialMemory(n.Name + "\n" + n.Description) {
			continue
		}
		cleanNodes = append(cleanNodes, n)
	}
	eps, _ := s.ListEpisodes(ctx, "all", "", time.Time{}, time.Time{}, 200)
	cleanEps := make([]MemoryEpisode, 0, len(eps))
	for _, ep := range eps {
		if isCredentialMemory(ep.Title + "\n" + ep.Summary) {
			continue
		}
		cleanEps = append(cleanEps, ep)
	}
	routines, _ := s.ListRoutines(ctx, false, 1)
	settings, _ := s.GetSettings(ctx)
	proactive := s.GetProactiveSettings(ctx)

	payload := MemoryBackupPayload{
		SchemaVersion: memoryBackupSchemaVersion,
		ExportedAt:    time.Now().UTC(),
		Nodes:         cleanNodes,
		Edges:         g.Edges,
		Episodes:      cleanEps,
		Routines:      routines,
		Settings:      settings,
		Proactive:     proactive,
	}
	digest, err := computeBackupDigest(&payload)
	if err != nil {
		return EncryptedMemoryBackup{}, err
	}
	payload.SHA256 = digest

	plain, err := json.Marshal(payload)
	if err != nil {
		return EncryptedMemoryBackup{}, err
	}
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rand.Reader, salt); err != nil {
		return EncryptedMemoryBackup{}, err
	}
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, memoryBackupPBKDF2Iterations, 32)
	if err != nil {
		return EncryptedMemoryBackup{}, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return EncryptedMemoryBackup{}, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil {
		return EncryptedMemoryBackup{}, err
	}
	nonce := make([]byte, gcm.NonceSize())
	if _, err := io.ReadFull(rand.Reader, nonce); err != nil {
		return EncryptedMemoryBackup{}, err
	}
	ct := gcm.Seal(nil, nonce, plain, nil)
	return EncryptedMemoryBackup{
		SchemaVersion: memoryBackupSchemaVersion,
		Algorithm:     "AES-256-GCM",
		KDF:           "PBKDF2-HMAC-SHA256",
		Iterations:    memoryBackupPBKDF2Iterations,
		Salt:          base64.StdEncoding.EncodeToString(salt),
		Nonce:         base64.StdEncoding.EncodeToString(nonce),
		Ciphertext:    base64.StdEncoding.EncodeToString(ct),
		SHA256:        digest,
	}, nil
}

// RestoreEncryptedBackup validates schema version, AES-256-GCM auth tag, SHA-256
// integrity digest, and rejects credentials. Destructive replace mode requires confirmed=true.
func (s *MemoryGraphStore) RestoreEncryptedBackup(ctx context.Context, backup EncryptedMemoryBackup, passphrase string, replace, confirmed bool) (map[string]int, error) {
	if s == nil || s.db == nil {
		return nil, errors.New("memory graph is unavailable")
	}
	if replace && !confirmed {
		return nil, errors.New("explicit confirmation is required before destructive restore")
	}
	if backup.SchemaVersion != memoryBackupSchemaVersion {
		return nil, fmt.Errorf("unsupported backup schema version %d (expected %d)", backup.SchemaVersion, memoryBackupSchemaVersion)
	}
	if backup.Algorithm != "AES-256-GCM" || backup.Iterations < 10000 || backup.Iterations > 1000000 {
		return nil, errors.New("invalid backup encryption metadata")
	}
	salt, err := base64.StdEncoding.DecodeString(backup.Salt)
	if err != nil || len(salt) < 8 {
		return nil, errors.New("invalid backup salt")
	}
	nonce, err := base64.StdEncoding.DecodeString(backup.Nonce)
	if err != nil {
		return nil, errors.New("invalid backup nonce")
	}
	ct, err := base64.StdEncoding.DecodeString(backup.Ciphertext)
	if err != nil {
		return nil, errors.New("invalid backup ciphertext")
	}
	key, err := pbkdf2.Key(sha256.New, passphrase, salt, backup.Iterations, 32)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(key)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(block)
	if err != nil || len(nonce) != gcm.NonceSize() {
		return nil, errors.New("invalid backup GCM parameters")
	}
	plain, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		return nil, errors.New("backup decryption failed (wrong passphrase or corrupted backup)")
	}
	var payload MemoryBackupPayload
	if err := json.Unmarshal(plain, &payload); err != nil {
		return nil, errors.New("invalid backup payload")
	}
	digest, err := computeBackupDigest(&payload)
	if err != nil || digest != payload.SHA256 || (backup.SHA256 != "" && digest != backup.SHA256) {
		return nil, errors.New("backup integrity verification failed")
	}

	if replace {
		if err := s.DeleteAll(ctx); err != nil {
			return nil, err
		}
	}

	counts := map[string]int{"nodes": 0, "edges": 0, "episodes": 0, "routines": 0}
	idMap := map[string]string{}
	for _, n := range payload.Nodes {
		if isCredentialMemory(n.Name + "\n" + n.Description) {
			continue
		}
		origID := n.ID
		if !replace {
			// Prevent duplicate nodes when merging
			if existing, fErr := s.FindNode(ctx, n.Category, n.Name); fErr == nil && existing.ID != "" {
				idMap[origID] = existing.ID
				continue
			}
			n.ID = ""
		}
		saved, e := s.UpsertNode(ctx, n)
		if e == nil {
			idMap[origID] = saved.ID
			counts["nodes"]++
		}
	}
	for _, edge := range payload.Edges {
		src := idMap[edge.Source]
		tgt := idMap[edge.Target]
		if src == "" || tgt == "" || src == tgt {
			continue
		}
		edge.ID = ""
		edge.Source = src
		edge.Target = tgt
		if _, e := s.AddEdge(ctx, edge); e == nil {
			counts["edges"]++
		}
	}
	for _, ep := range payload.Episodes {
		if isCredentialMemory(ep.Title + "\n" + ep.Summary) {
			continue
		}
		if _, e := s.RecordEpisode(ctx, ep); e == nil {
			counts["episodes"]++
		}
	}
	for _, r := range payload.Routines {
		if strings.TrimSpace(r.TriggerPattern) == "" || isCredentialMemory(r.Name+"\n"+r.TriggerPattern) {
			continue
		}
		_ = s.ObserveCommand(ctx, r.TriggerPattern)
		counts["routines"]++
	}
	_, _ = s.UpdateSettings(ctx, payload.Settings)
	_, _ = s.UpdateProactiveSettings(ctx, payload.Proactive)
	return counts, nil
}
