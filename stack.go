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

/*
由于栈的特性是后进先出，读和写操作都在栈顶进行，因此使用读写互斥锁即可保证线程安全
如果用无锁实现，在更新栈顶时其他读写协程都会自旋等待，性能较差。
*/

// New 创建一个栈，如果cap小于1，则使用默认值DefaultCap，如果大于MaxCap，则使用MaxCap.
func New[T any](cap int) *Type[T] {
	var s Type[T]
	s.Init(cap)
	return &s
}

// Type[T any] 栈的泛式实现。使用互斥锁保证线程安全
type Type[T any] struct {
	cap atomic.Uint32
	top atomic.Uint32

	// 互斥锁
	once sync.Once
	mu   sync.RWMutex

	data []T
}

var errStackFull = errors.New("Type[T]: stack is full")

// Init 初始化栈，如果cap小于1，则使用默认值DefaultCap，如果大于MaxCap，则使用MaxCap
func (s *Type[T]) Init(cap int) {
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
func (s *Type[T]) Cap() int {
	return int(s.cap.Load())
}

// Len 返回栈的长度
func (s *Type[T]) Len() int {
	return int(s.top.Load())
}

// Empty 判断栈是否为空
func (s *Type[T]) Empty() bool {
	return s.Len() == 0
}

// Full 判断栈是否已满
func (s *Type[T]) Full() bool {
	return s.Len() == s.Cap()
}

// Push 向栈中压入一个元素，返回是否成功
func (s *Type[T]) Push(val T) bool {
	if s.Full() && s.Cap() > 0 {
		return false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.Init(DefaultCap)
	}
	top := s.top.Load()
	cap := s.cap.Load()
	if top >= cap {
		return false
	}
	s.data[top] = val
	s.top.Add(1)
	return true
}

// Pop 从栈中弹出一个元素，返回值和是否成功
func (s *Type[T]) Pop() (val T, ok bool) {
	if s.Empty() {
		return val, false
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Empty() {
		return val, false
	}
	idx := s.top.Add(^uint32(0)) // top-1
	val = s.data[idx]
	var zero T
	s.data[idx] = zero
	return val, true
}

// PushBatch 批量压入元素，非全量入栈时，返回成功数量和是否成功
func (s *Type[T]) BatchPush(vals ...T) (int, error) {
	valslen := uint32(len(vals))
	if valslen < 1 {
		return 0, nil
	}
	if s.Full() && s.Cap() > 0 {
		return 0, errStackFull
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.data == nil {
		s.Init(DefaultCap)
	}
	top := s.top.Load()
	cap := s.cap.Load()
	if top >= cap {
		return 0, errStackFull
	}
	num := cap - top
	if num > valslen {
		num = valslen
	}
	for i := uint32(0); i < num; i++ {
		s.data[top+i] = vals[i]
	}
	s.top.Add(num)
	return int(num), nil
}

// PopBatch 批量弹出元素，count是期望弹出的数量，返回实际弹出的元素
func (s *Type[T]) BatchPop(count int) []T {
	if s.Empty() || count < 1 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	top := s.top.Load()
	if top < 1 {
		return nil
	}
	needPopNum := uint32(count)
	if needPopNum > top {
		needPopNum = top
	}
	result := make([]T, needPopNum)
	var zero T
	for i := uint32(0); i < needPopNum; i++ {
		idx := (top - 1) - i
		result[i] = s.data[idx]
		s.data[idx] = zero
	}
	// 减一个数等于加反码+1
	s.top.Add(^uint32(needPopNum) + 1)
	return result

}

// Top 返回栈顶元素，不弹出
func (s *Type[T]) Top() (val T, ok bool) {
	if s.Empty() {
		return val, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	top := s.top.Load()
	if top < 1 {
		return val, false
	}
	return s.data[top-1], true
}

// All 返回栈中所有元素
func (s *Type[T]) All() []T {
	if s.Empty() {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	top := s.top.Load()
	if top < 1 {
		return nil
	}
	result := make([]T, top)
	for i := uint32(0); i < top; i++ {
		result[i] = s.data[top-1-i]
	}
	return result
}

// Clear 清空栈
func (s *Type[T]) Clean() {
	if s.Empty() {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	top := s.top.Load()
	if top < 1 {
		return
	}
	s.top.Store(0)
	var zero T
	for i := uint32(0); i < top; i++ {
		s.data[i] = zero
	}
}
