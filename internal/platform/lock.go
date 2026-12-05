package platform

import (
	"context"
	"errors"
	"fmt"
	"os"
	"time"
)

// lockPollInterval is how often Lock retries while another holder has the lock.
const lockPollInterval = 10 * time.Millisecond

// FileLock is an exclusive lock on a file, held across processes and goroutines.
// Lock a dedicated lock file, not the file being written: on Windows the lock
// is mandatory and blocks other handles from writing the locked bytes.
type FileLock struct {
	file *os.File
}

// Lock takes an exclusive lock on path, creating the file (mode 0600) if needed.
// It waits until the lock is free or ctx is done, in which case the error
// wraps ctx.Err().
func Lock(ctx context.Context, path string) (*FileLock, error) {
	f, err := openForLock(path)
	if err != nil {
		return nil, err
	}
	if err := acquire(ctx, f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return &FileLock{file: f}, nil
}

// openForLock opens path for locking, creating it with mode 0600.
func openForLock(path string) (*os.File, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return nil, fmt.Errorf("open lock file: %w", err)
	}
	return f, nil
}

func acquire(ctx context.Context, f *os.File) error {
	ticker := time.NewTicker(lockPollInterval)
	defer ticker.Stop()
	for {
		ok, err := tryLock(f, false)
		if err != nil || ok {
			return err
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

// Close releases the lock. Calling it again is a no-op.
func (l *FileLock) Close() error {
	if l == nil || l.file == nil {
		return nil
	}
	err := unlock(l.file)
	closeErr := l.file.Close()
	l.file = nil
	return errors.Join(err, closeErr)
}

// ErrLocked is returned by TryLock when another holder has the lock.
var ErrLocked = errors.New("locked by another process")

// TryLock is Lock without waiting: it returns ErrLocked when the lock is held.
func TryLock(path string) (*FileLock, error) {
	return tryLockPath(path, false)
}

// TryLockShared is TryLock for a shared lock: other shared holders may hold it
// too, and it returns ErrLocked only while an exclusive lock is held.
func TryLockShared(path string) (*FileLock, error) {
	return tryLockPath(path, true)
}

func tryLockPath(path string, shared bool) (*FileLock, error) {
	f, err := openForLock(path)
	if err != nil {
		return nil, err
	}
	ok, err := tryLock(f, shared)
	if err == nil && !ok {
		err = ErrLocked
	}
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("lock %s: %w", path, err)
	}
	return &FileLock{file: f}, nil
}
