package stack_test

import (
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"unsafe"

	"github.com/min1324/stack"
)

// Interface use in stack,sueue testing
type Interface interface {
	Top() (value any, ok bool)
	Init(cap int)
	Push(value any) bool
	Pop() (value any, ok bool)
}

func TestInit(t *testing.T) {
	const cap = 10
	var s stack.MuxSlice
	if s.Len() != 0 || s.Cap() != 0 || !s.IsFull() || !s.IsEmpty() {
		t.Fatalf("Init failed")
	}
	s.Init(cap)
	if s.Cap() != cap {
		t.Fatalf("Init failed cap=%d,want:%d", s.Cap(), cap)
	}
	if s.Len() != 0 || !s.IsEmpty() {
		t.Fatalf("Init failed len=%d,want:%d", s.Len(), 0)
	}
	s.Init(cap * 2)
	if s.Cap() != cap {
		t.Fatalf("Init 2 failed cap=%d,want:%d", s.Cap(), cap)
	}
	if s.Len() != 0 || !s.IsEmpty() {
		t.Fatalf("Init 2 failed len=%d,want:%d", s.Len(), 0)
	}
}

func TestNil(t *testing.T) {
	var s stack.MuxSlice
	// 空值测试
	var nullPtrs = unsafe.Pointer(nil)
	if !s.Push(nullPtrs) {
		t.Fatalf("Push nullPtrs failed")
	}

	if v, ok := s.Pop(); !ok || nullPtrs != v {
		t.Fatalf("Push nullPtrs want:%v, real:%v,%v", nullPtrs, v, ok)
	}
	var null = new(any)
	if !s.Push(null) {
		t.Fatalf("Push null failed")
	}
	if v, ok := s.Pop(); !ok || null != v {
		t.Fatalf("Push null want:%v, real:%v", null, v)
	}

	if !s.Push(nil) {
		t.Fatalf("Push nil failed")
	}
	if v, ok := s.Pop(); !ok || nil != v {
		t.Fatalf("Push nil want:nil, real:%v", v)
	}
}

func TestUnion(t *testing.T) {
	var s stack.MuxSlice

	if v, ok := s.Top(); ok || v != nil {
		t.Fatalf("init Top != nil :%v,%v", v, ok)
	}

	if v, ok := s.Pop(); ok {
		t.Fatalf("init Pop != nil :%v", v)
	}

	// Push
	var num = 5

	if !s.Push(num) {
		t.Fatalf("Push %d failed", num)
	}

	if v, ok := s.Top(); !ok || v != num {
		t.Fatalf("Push Top != %v :%v,%v", num, v, ok)
	}
	if v, ok := s.Pop(); !ok || v != num {
		t.Fatalf("Push Pop != %v :%v,%v", num, v, ok)
	}

	// push full stack
	const cap = 10
	s = stack.MuxSlice{}
	s.Init(cap)
	for i := 0; i < cap; i++ {
		if !s.Push(i) {
			t.Fatalf("Push not full failed, i=%d", i)
		}
	}
	if !s.IsFull() {
		t.Fatalf("IsFull err")
	}
	if s.Push(0) {
		t.Fatalf("Push of full stack")
	}

}

func TestValue(t *testing.T) {
	const cap = 10
	var s stack.MuxSlice
	s.Init(cap)

	// 储存顺序测试
	// stack顺序反过来
	array := make([]int, cap)
	for i := 0; i < cap; i++ {
		array[i] = i
	}
	for i := 0; i < cap; i++ {
		if !s.Push(array[i]) {
			t.Fatalf("Push %d failed", i)
		}
	}
	for i := 0; i < cap; i++ {
		if v, ok := s.Pop(); !ok || v != array[cap-i-1] {
			t.Fatalf("Push Pop != %v :%v,%v", array[cap-i-1], v, ok)
		}
	}
	// all
	for i := 0; i < cap; i++ {
		if !s.Push(array[i]) {
			t.Fatalf("Push %d failed", i)
		}
	}
	result := s.All()
	if len(result) != cap {
		t.Fatalf("All len != %d :%v", cap, len(result))
	}
	for i := 0; i < cap; i++ {
		if result[i] != array[cap-i-1] {
			t.Fatalf("All != %v :%v", array[cap-i-1], result[i])
		}
	}
}

func TestConcurrent(t *testing.T) {
	var s stack.MuxSlice

	var wg sync.WaitGroup
	goNum := runtime.NumCPU()
	var max = 100000
	// q.Init(max)

	var args = make([]uint32, max)
	var result sync.Map
	var done uint32

	for i := range args {
		args[i] = uint32(i)
	}
	// Pop
	wg.Add(goNum)
	for i := 0; i < goNum; i++ {
		go func() {
			defer wg.Done()
			for {
				if _, ok := s.Top(); atomic.LoadUint32(&done) == 1 && !ok {
					break
				}
				v, ok := s.Pop()
				if ok {
					result.Store(v, v)
				}
			}
		}()
	}
	// Push
	wg.Add(goNum)
	var gbCount uint32 = 0
	for i := 0; i < goNum; i++ {
		go func() {
			defer wg.Done()
			for {
				c := atomic.AddUint32(&gbCount, 1)
				if c >= uint32(max) {
					break
				}
				for !s.Push(c) {
				}
			}
		}()
	}
	// wait until finish Push
	for {
		c := atomic.LoadUint32(&gbCount)
		if c >= uint32(max) {
			break
		}
		runtime.Gosched()
	}
	// wait until Pop
	atomic.StoreUint32(&done, 1)
	wg.Wait()

	// check
	for i := 1; i < max; i++ {
		e := args[i]
		v, ok := result.Load(e)
		if !ok {
			t.Errorf("err miss:%v,ok:%v,e:%v ", v, ok, e)
		}
	}
}

func TestPoolPop_LFSlice(t *testing.T) {
	var s stack.MuxSlice

	const P = 10
	var N int = 2e6
	if testing.Short() {
		N = 1e3
	}
	s.Init(N)

	have := make([]int32, N)
	var stop int32
	var wg sync.WaitGroup
	record := func(val int) {
		atomic.AddInt32(&have[val], 1)
		if val == N-1 {
			atomic.StoreInt32(&stop, 1)
		}
	}

	// Start P-1 consumers.
	for i := 1; i < P; i++ {
		wg.Add(1)
		go func() {
			fail := 0
			for atomic.LoadInt32(&stop) == 0 {
				val, ok := s.Pop()
				if ok {
					fail = 0
					record(val.(int))
				} else {
					// Speed up the test by
					// allowing the pusher to run.
					if fail++; fail%100 == 0 {
						runtime.Gosched()
					}
				}
			}
			wg.Done()
		}()
	}

	// Start 1 producer.
	nPopHead := 0
	wg.Add(1)
	go func() {
		for j := 0; j < N; j++ {
			for !s.Push(j) {
				// Allow a popper to run.
				runtime.Gosched()
			}
			if j%10 == 0 {
				val, ok := s.Pop()
				if ok {
					nPopHead++
					record(val.(int))
				}
			}
		}
		wg.Done()
	}()
	wg.Wait()

	// Check results.
	for i, count := range have {
		if count != 1 {
			t.Errorf("expected have[%d] = 1, got %d", i, count)
		}
	}
	// Check that at least some PopHeads succeeded. We skip this
	// check in short mode because it's common enough that the
	// queue will stay nearly empty all the time and a PopTail
	// will happen during the window between every PushHead and
	// PopHead.
	if !testing.Short() && nPopHead == 0 {
		t.Errorf("popHead never succeeded")
	}
}

func TestMuxType_BatchPush(t *testing.T) {
	const cap = 10
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		vals    []any
		want    int
		wantErr bool
	}{
		// TODO: Add test cases.
		{"empty", []any{}, 0, false},
		{"one", []any{"one"}, 1, false},
		{"three", []any{"one", "two", "three"}, 3, false},
		{"full", []any{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}, 10, false},
		{"overfull", []any{"one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten", "eleven"}, 0, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// TODO: construct the receiver type.
			var s stack.MuxSlice
			s.Init(cap)
			got, gotErr := s.BatchPush(tt.vals...)
			if gotErr != nil {
				if !tt.wantErr {
					t.Errorf("BatchPush() failed: %v", gotErr)
				}
				return
			}
			if tt.wantErr {
				t.Fatal("BatchPush() succeeded unexpectedly")
			}
			// TODO: update the condition below to compare got with tt.want.
			if got != tt.want {
				t.Errorf("BatchPush() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestMuxType_BatchPop(t *testing.T) {
	const cap = 4
	tests := []struct {
		name string // description of this test case
		// Named input parameters for target function.
		prePush []any
		count   int
		want    []any
	}{
		// TODO: Add test cases.
		{"empty", []any{}, 0, []any{}},
		{"one", []any{"one"}, 1, []any{"one"}},
		{"three", []any{"one", "two", "three"}, 3, []any{"three", "two", "one"}},
		{"full", []any{"one", "two", "three", "four"}, 4, []any{"four", "three", "two", "one"}},
		{"overfull", []any{"one", "two", "three", "four", "five"}, 4, []any{"four", "three", "two", "one"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// TODO: construct the receiver type.
			var s stack.MuxSlice
			s.Init(cap)
			for _, v := range tt.prePush {
				s.Push(v)
			}
			got := s.BatchPop(tt.count)
			// TODO: update the condition below to compare got with tt.want.
			if len(got) != tt.count {
				t.Errorf("BatchPop() num = %v, want %v", len(got), tt.want)
			}
			for i, v := range got {
				if v != tt.want[i] {
					t.Errorf("BatchPop() = %v, want %v", got, tt.want)
				}
			}
		})
	}
}
