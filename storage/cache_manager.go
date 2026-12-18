package storage

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/normen/whatscli/cache"
)

type CacheUI interface {
	ChooseCacheMode(bool) CacheMode
	PromptCachePassphrase(bool) (string, bool)
	RecoverCache(error) CacheRecovery
	SetChats([]Chat)
	PrintError(error)
	PrintText(string)
}

type Manager struct {
	db             *MessageDatabase
	uiHandler      CacheUI
	path           string
	cacheMu        sync.Mutex
	cache          *cache.File
	cacheAccountID string
	memoryOnly     bool
	hydrateMessage func(*Message)
}

func NewManager(db *MessageDatabase, ui CacheUI, path string, hydrateMessage func(*Message)) *Manager {
	return &Manager{db: db, uiHandler: ui, path: path, hydrateMessage: hydrateMessage}
}

func (sm *Manager) cachePath() string {
	return sm.path
}

func (sm *Manager) Password(mode CacheMode) (string, bool) {
	if mode == CacheEncryptedPassphrase {
		return sm.uiHandler.PromptCachePassphrase(true)
	}
	return "", true
}

func (sm *Manager) createCache(path, accountID string, mode CacheMode, password string) (*cache.File, error) {
	if mode != CacheUnencrypted && mode != CacheEncrypted && mode != CacheEncryptedPassphrase {
		return nil, errors.New("unknown message cache mode")
	}
	data, err := sm.db.Snapshot(accountID)
	if err != nil {
		return nil, fmt.Errorf("cannot prepare message cache: %w", err)
	}
	return cache.Create(path, mode != CacheUnencrypted, password, cache.SystemKeys(), data)
}

func temporaryCachePath(path, pattern string) (string, error) {
	file, err := os.CreateTemp(filepath.Dir(path), pattern)
	if err != nil {
		return "", err
	}
	name := file.Name()
	if err := file.Close(); err != nil {
		return "", errors.Join(err, os.Remove(name))
	}
	return name, nil
}

func backupPrefix(path string) string {
	return filepath.Base(path) + ".backup-"
}

func (sm *Manager) replaceCache(path string, removeOld bool, accountID string, mode CacheMode, password string) (*cache.File, error) {
	temp, err := temporaryCachePath(path, ".whatscli-cache-new-*")
	if err != nil {
		return nil, fmt.Errorf("cannot prepare new cache: %w", err)
	}
	if err = os.Remove(temp); err != nil {
		return nil, err
	}
	replacement, err := sm.createCache(temp, accountID, mode, password)
	if err != nil {
		return nil, err
	}
	backup, err := temporaryCachePath(path, backupPrefix(path)+"*")
	if err != nil {
		return nil, errors.Join(err, replacement.Delete())
	}
	if err = os.Rename(path, backup); err != nil {
		removeErr := os.Remove(backup)
		return nil, errors.Join(err, removeErr, replacement.Delete())
	}
	if err = replacement.Move(path); err != nil {
		restoreErr := os.Rename(backup, path)
		return nil, errors.Join(err, restoreErr, replacement.Delete())
	}
	if removeOld {
		header, inspectErr := cache.Inspect(backup)
		if err := os.Remove(backup); err != nil {
			sm.uiHandler.PrintError(fmt.Errorf("new cache created, but old cache could not be deleted: %w", err))
		} else if inspectErr == nil && header.Encrypted {
			if err := cache.RemoveKey(header, cache.SystemKeys()); err != nil {
				sm.uiHandler.PrintError(fmt.Errorf("old cache deleted, but its credential could not be removed: %w", err))
			}
		} else if inspectErr != nil {
			sm.uiHandler.PrintText("Old cache deleted; its credential could not be identified.")
		}
		if err := clearCacheBackups(path); err != nil {
			sm.uiHandler.PrintError(err)
		}
	} else {
		sm.uiHandler.PrintText("Previous cache preserved at: " + backup)
	}
	return replacement, nil
}

func (sm *Manager) Open(accountID string) error {
	return sm.openCacheAt(sm.cachePath(), accountID)
}

func (sm *Manager) openCacheAt(path, accountID string) error {
	sm.cacheMu.Lock()
	if sm.cache != nil || sm.memoryOnly {
		boundAccountID := sm.cacheAccountID
		memoryOnly := sm.memoryOnly
		sm.cacheMu.Unlock()
		if boundAccountID != accountID {
			return errors.New("open message cache belongs to a different WhatsApp account; use /reset before connecting another account")
		}
		if memoryOnly {
			return sm.enableMemoryOnly(path)
		}
		return nil
	}
	sm.cacheMu.Unlock()

	if _, err := os.Stat(path + ".disabled"); err == nil {
		if err := sm.enableMemoryOnly(path); err != nil {
			return err
		}
		sm.cacheMu.Lock()
		sm.cacheAccountID = accountID
		sm.cacheMu.Unlock()
		return nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("cannot check message cache preference: %w", err)
	}
	for {
		header, err := cache.Inspect(path)
		if errors.Is(err, os.ErrNotExist) {
			mode := sm.uiHandler.ChooseCacheMode(true)
			if mode == CacheMemoryOnly {
				if err := sm.enableMemoryOnly(path); err != nil {
					return err
				}
				sm.cacheMu.Lock()
				sm.cacheAccountID = accountID
				sm.cacheMu.Unlock()
				return nil
			}
			if mode == CacheCancel {
				return errors.New("message cache setup cancelled")
			}
			password, ok := sm.Password(mode)
			if !ok {
				return errors.New("message cache setup cancelled")
			}
			file, err := sm.createCache(path, accountID, mode, password)
			if err == nil {
				sm.cacheMu.Lock()
				sm.cache = file
				sm.cacheAccountID = accountID
				sm.cacheMu.Unlock()
				return nil
			}
			return fmt.Errorf("message cache setup failed: %w", err)
		}
		if err == nil {
			password := ""
			if header.Encrypted && header.Passphrase {
				var ok bool
				password, ok = sm.uiHandler.PromptCachePassphrase(false)
				if !ok {
					return errors.New("message cache unlock cancelled")
				}
			}
			var file *cache.File
			var data []byte
			file, data, err = cache.Open(path, password, cache.SystemKeys())
			if err == nil {
				err = sm.db.Restore(data, accountID, sm.hydrateMessage)
			}
			if err == nil {
				sm.cacheMu.Lock()
				sm.cache = file
				sm.cacheAccountID = accountID
				sm.cacheMu.Unlock()
				sm.uiHandler.SetChats(sm.db.GetChatIds())
				return nil
			}
		}
		action := sm.uiHandler.RecoverCache(err)
		switch action {
		case CacheRecoveryRetry:
			continue
		case CacheRecoveryKeep, CacheRecoveryDelete:
			mode := sm.uiHandler.ChooseCacheMode(action == CacheRecoveryDelete)
			if mode == CacheMemoryOnly {
				if err := sm.enableMemoryOnly(path); err != nil {
					return err
				}
				sm.cacheMu.Lock()
				sm.cacheAccountID = accountID
				sm.cacheMu.Unlock()
				return nil
			}
			if mode == CacheCancel {
				return errors.New("message cache setup cancelled")
			}
			password, ok := sm.Password(mode)
			if !ok {
				return errors.New("message cache setup cancelled")
			}
			file, replaceErr := sm.replaceCache(path, action == CacheRecoveryDelete, accountID, mode, password)
			if replaceErr != nil {
				return fmt.Errorf("cannot replace message cache: %w", replaceErr)
			}
			sm.cacheMu.Lock()
			sm.cache = file
			sm.cacheAccountID = accountID
			sm.cacheMu.Unlock()
			return nil
		default:
			return fmt.Errorf("message cache unavailable: %w", err)
		}
	}
}

func (sm *Manager) Save() {
	sm.cacheMu.Lock()
	defer sm.cacheMu.Unlock()
	if sm.cache == nil {
		return
	}
	data, err := sm.db.Snapshot(sm.cacheAccountID)
	if err == nil {
		err = sm.cache.Save(data)
	}
	if err != nil {
		sm.uiHandler.PrintError(fmt.Errorf("failed to save message cache: %w", err))
	}
}

func (sm *Manager) enableMemoryOnly(path string) error {
	sm.cacheMu.Lock()
	defer sm.cacheMu.Unlock()

	marker := path + ".disabled"
	file, err := os.OpenFile(marker, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if errors.Is(err, os.ErrExist) {
		info, statErr := os.Lstat(marker)
		if statErr != nil {
			return fmt.Errorf("cannot inspect memory-only preference: %w", statErr)
		}
		if !info.Mode().IsRegular() {
			return errors.New("memory-only preference is not a regular file")
		}
	} else if err != nil {
		return fmt.Errorf("cannot save memory-only preference: %w", err)
	} else if err := file.Close(); err != nil {
		return fmt.Errorf("cannot save memory-only preference: %w", err)
	}

	sm.memoryOnly = true
	if err := sm.deleteCacheFiles(path); err != nil {
		return fmt.Errorf("memory-only mode enabled, but existing cache deletion failed: %w", err)
	}
	return nil
}

func (sm *Manager) enablePersistentCache(path string, mode CacheMode, password string) error {
	sm.cacheMu.Lock()
	defer sm.cacheMu.Unlock()
	if !sm.memoryOnly {
		return errors.New("message caching is already enabled")
	}
	file, err := sm.createCache(path, sm.cacheAccountID, mode, password)
	if err != nil {
		return fmt.Errorf("cannot enable message cache: %w", err)
	}
	if err := os.Remove(path + ".disabled"); err != nil {
		return errors.Join(fmt.Errorf("cannot update message cache preference: %w", err), file.Delete())
	}
	sm.cache = file
	sm.memoryOnly = false
	return nil
}

// deleteCacheFiles requires cacheMu to be held.
func (sm *Manager) deleteCacheFiles(path string) error {
	var result error
	if sm.cache != nil {
		file := sm.cache
		sm.cache = nil
		if err := file.Delete(); err != nil {
			result = fmt.Errorf("failed to delete message cache: %w", err)
		}
	} else {
		header, inspectErr := cache.Inspect(path)
		if !errors.Is(inspectErr, os.ErrNotExist) {
			if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
				result = fmt.Errorf("failed to delete message cache: %w", err)
			} else if inspectErr != nil {
				result = fmt.Errorf("cache deleted, but its credential could not be identified: %w", inspectErr)
			} else if err := cache.RemoveKey(header, cache.SystemKeys()); err != nil {
				result = fmt.Errorf("cache deleted, but its credential could not be removed: %w", err)
			}
		}
	}
	return errors.Join(result, clearCacheBackups(path))
}

func (sm *Manager) Clear() error {
	sm.cacheMu.Lock()
	defer sm.cacheMu.Unlock()
	defer func() {
		sm.db.Clear()
	}()
	sm.cacheAccountID = ""
	return sm.deleteCacheFiles(sm.cachePath())
}

func (sm *Manager) ResetPreference() error {
	sm.cacheMu.Lock()
	defer sm.cacheMu.Unlock()
	if err := os.Remove(sm.cachePath() + ".disabled"); err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("failed to remove message cache preference: %w", err)
	}
	sm.memoryOnly = false
	return nil
}

func (sm *Manager) EnableMemoryOnly() error {
	return sm.enableMemoryOnly(sm.path)
}

func (sm *Manager) EnablePersistentCache(mode CacheMode, password string) error {
	return sm.enablePersistentCache(sm.path, mode, password)
}

func (sm *Manager) SetAccountID(accountID string) {
	sm.cacheMu.Lock()
	defer sm.cacheMu.Unlock()
	sm.cacheAccountID = accountID
}

func clearCacheBackups(path string) error {
	directory := filepath.Dir(path)
	entries, err := os.ReadDir(directory)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("cannot list old cache backups: %w", err)
	}
	var result error
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), backupPrefix(path)) {
			continue
		}
		suffix := strings.TrimPrefix(entry.Name(), backupPrefix(path))
		if suffix == "" || strings.Trim(suffix, "0123456789") != "" {
			continue
		}
		if !entry.Type().IsRegular() {
			result = errors.Join(result, fmt.Errorf("cannot delete non-regular cache backup %s", entry.Name()))
			continue
		}
		backup := filepath.Join(directory, entry.Name())
		header, inspectErr := cache.Inspect(backup)
		if err := os.Remove(backup); err != nil {
			result = errors.Join(result, fmt.Errorf("cannot delete cache backup %s: %w", entry.Name(), err))
		} else if inspectErr != nil {
			result = errors.Join(result, fmt.Errorf("deleted cache backup %s but could not identify its credential: %w", entry.Name(), inspectErr))
		} else if err := cache.RemoveKey(header, cache.SystemKeys()); err != nil {
			result = errors.Join(result, fmt.Errorf("cannot delete credential for cache backup %s: %w", entry.Name(), err))
		}
	}
	return result
}
