package global

import "sync"

type StripedMutex struct {
	locks []sync.Mutex
	mask  uint32
}

var Mutex *StripedMutex

func InitStripedMutex() {
	Mutex = NewStripedMutex(1024)
}

// NewStripedMutex size 必须是 2 的幂（如 256、1024）
func NewStripedMutex(size uint32) *StripedMutex {
	if size == 0 || (size&(size-1)) != 0 {
		panic("size must be a power of 2")
	}
	return &StripedMutex{
		locks: make([]sync.Mutex, size),
		mask:  size - 1,
	}
}

func (s *StripedMutex) get(key string) *sync.Mutex {
	var h uint32 = 2166136261
	for i := 0; i < len(key); i++ {
		h ^= uint32(key[i])
		h *= 16777619
	}
	return &s.locks[h&s.mask]
}

func (s *StripedMutex) Lock(key string) {
	s.get(key).Lock()
}
func (s *StripedMutex) Unlock(key string) {
	s.get(key).Unlock()
}
func (s *StripedMutex) TryLock(key string) bool {
	return s.get(key).TryLock()
}
