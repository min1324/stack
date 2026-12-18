package stack

import (
	"errors"
	"sync"
	"sync/atomic"
)

const (
	// initSize init when not provite cap,use initSize
	MaxCap     = 1<<32 - 1
	DefaultCap = 1 << 8
)

func New(cap int) *MuxSlice {
	var s MuxSlice
	s.Init(cap)
	return &s
}

func NewType[T any](cap int) *MuxType[T] {
	var s MuxType[T]
	s.Init(cap)
	return &s
}

// MuxSlice 固定大小的互斥锁数组栈
type MuxSlice struct {
	MuxType[any]
}

// MuxType[T any] 栈的泛式实现。使用互斥锁保证线程安全
type MuxType[T any] struct {
	cap atomic.Uint32
	top atomic.Uint32

	// 互斥锁
	once sync.Once
	mu   sync.RWMutex

	data []T
}

var errStackFull = errors.New("MuxSlice: stack is full")

// Init 初始化栈，如果cap小于1，则使用默认值DefaultCap，如果大于MaxCap，则使用MaxCap
func (s *MuxType[T]) Init(cap int) {
	s.once.Do(func() {
		if cap < 1 {
			cap = DefaultCap
		}
		if cap > MaxCap {
			cap = MaxCap
		}
		s.data = make([]T, cap)
		s.cap.Store(uint32(cap))
	})
}

// Cap 返回栈的容量
func (s *MuxType[T]) Cap() int {
	return int(s.cap.Load())
}

// Len 返回栈的长度
func (s *MuxType[T]) Len() int {
	return int(s.top.Load())
}

// Empty 判断栈是否为空
func (s *MuxType[T]) Empty() bool {
	return s.top.Load() == 0
}

// Full 判断栈是否已满
func (s *MuxType[T]) Full() bool {
	return s.top.Load() == s.cap.Load()
}

// Push 向栈中压入一个元素，返回是否成功
func (s *MuxType[T]) Push(val T) bool {
	top := s.top.Load()
	cap := s.cap.Load()
	if top >= cap && cap > 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.Init(DefaultCap)
	}

	top = s.top.Load()
	cap = s.cap.Load()
	if top >= cap { // dobule check
		return false
	}
	s.data[top] = val
	s.top.Add(1)
	return true
}

// Pop 从栈中弹出一个元素，返回值和是否成功
func (s *MuxType[T]) Pop() (val T, ok bool) {
	top := s.top.Load()
	if top < 1 {
		return val, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	top = s.top.Load()
	if top < 1 {
		return val, false
	}
	idx := s.top.Add(^uint32(0))
	val = s.data[idx]
	var zero T
	s.data[idx] = zero
	return val, true
}

// PushBatch 批量压入元素，返回成功数量和是否成功
// 全量入栈，如果栈已满，则返回errStackFull
func (s *MuxType[T]) BatchPush(vals ...T) (int, error) {
	vslen := uint32(len(vals))
	if vslen < 1 {
		return 0, nil
	}
	top := s.top.Load()
	cap := s.cap.Load()
	if top+vslen > cap && cap > 0 {
		return 0, errStackFull
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.Init(DefaultCap)
	}

	top = s.top.Load()
	cap = s.cap.Load()
	if top+vslen > cap {
		return 0, errStackFull
	}
	for i := uint32(0); i < vslen; i++ {
		s.data[top+i] = vals[i]
	}
	s.top.Add(vslen)
	return int(vslen), nil
}

// PopBatch 批量弹出元素，count是期望弹出的数量，返回实际弹出的元素
func (s *MuxType[T]) BatchPop(count int) []T {
	top := s.top.Load()
	if top < 1 || count < 1 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	top = s.top.Load()
	var needPopNum = uint32(count)
	if needPopNum > top {
		needPopNum = top
	}
	result := make([]T, needPopNum)
	var zero T
	for i := uint32(0); i < needPopNum; i++ {
		result[i] = s.data[top-1-i]
		s.data[top-1-i] = zero
	}
	// 减一个数等于加反码+1
	s.top.Add(^uint32(needPopNum) + 1)
	return result

}

// Top 返回栈顶元素，不弹出
func (s *MuxType[T]) Top() (val T, ok bool) {
	top := s.top.Load()
	if top < 1 {
		return val, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	top = s.top.Load()
	if top < 1 {
		return val, false
	}
	return s.data[top-1], true
}

// All 返回栈中所有元素
func (s *MuxType[T]) All() []T {
	top := s.top.Load()
	if top < 1 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	top = s.top.Load()
	if top < 1 {
		return nil
	}
	result := make([]T, 0, top)
	for i := uint32(0); i < top; i++ {
		result = append(result, s.data[top-i-1])
	}
	return result
}

// Clear 清空栈
func (s *MuxType[T]) Clean() {
	top := s.top.Load()
	if top < 1 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	top = s.top.Load()
	if top < 1 {
		return
	}
	s.top.Store(0)
}
