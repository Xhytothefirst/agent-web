package service

import (
	"errors"
	"reflect"
	"testing"
	"time"
)

type copySrc struct {
	Name string
	Age  int
	At   time.Time
	Tags []string
}

type copyDst struct {
	Name string
	Age  int64
	At   time.Time
	Tags []string
}

func TestCopyValStructSlice(t *testing.T) {
	now := time.Now()
	src := []copySrc{
		{Name: "a", Age: 1, At: now, Tags: []string{"x"}},
		{Name: "b", Age: 2, At: now},
	}
	got, err := CopyVal[copyDst](src)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("len = %d, want 2", len(got))
	}
	if got[0].Name != "a" || got[0].Age != 1 || !got[0].At.Equal(now) || len(got[0].Tags) != 1 {
		t.Fatalf("got[0] = %+v", got[0])
	}
	// 结果切片独立，修改不影响源
	got[1].Name = "changed"
	if src[1].Name != "b" {
		t.Fatal("dst shares backing array with src")
	}
}

func TestCopyValBasic(t *testing.T) {
	ints, err := CopyVal[int64]([]int{1, 2, 3})
	if err != nil || len(ints) != 3 || ints[2] != 3 {
		t.Fatalf("int→int64: %v %v", ints, err)
	}
	same, err := CopyVal[int]([]int{1, 2})
	if err != nil || len(same) != 2 || same[0] != 1 {
		t.Fatalf("int→int: %v %v", same, err)
	}
	strs, err := CopyVal[string]([]string{"a", "b"})
	if err != nil || len(strs) != 2 || strs[1] != "b" {
		t.Fatalf("string→string: %v %v", strs, err)
	}
}

func TestCopyValPointers(t *testing.T) {
	a := copySrc{Name: "a", Age: 1}

	// []*S → []D
	got1, err := CopyVal[copyDst]([]*copySrc{&a, nil})
	if err != nil || got1[0].Name != "a" || !reflect.DeepEqual(got1[1], copyDst{}) {
		t.Fatalf("*S→D: %+v %v", got1, err)
	}
	// []S → []*D
	got2, err := CopyVal[*copyDst]([]copySrc{a})
	if err != nil || got2[0] == nil || got2[0].Name != "a" || got2[0].Age != 1 {
		t.Fatalf("S→*D: %+v %v", got2, err)
	}
	// []*S → []*D，nil 元素保持 nil
	got3, err := CopyVal[*copyDst]([]*copySrc{&a, nil})
	if err != nil || got3[0] == nil || got3[0].Name != "a" || got3[1] != nil {
		t.Fatalf("*S→*D: %+v %v", got3, err)
	}
	// 指针副本独立
	got3[0].Name = "changed"
	if a.Name != "a" {
		t.Fatal("*S→*D should copy pointee")
	}
}

func TestCopyValMap(t *testing.T) {
	src := []map[string]int{{"a": 1}, nil}
	got, err := CopyVal[map[string]int64](src)
	if err != nil || got[0]["a"] != 1 || got[1] != nil {
		t.Fatalf("map[string]int→map[string]int64: %+v %v", got, err)
	}
	// map 副本独立
	got[0]["a"] = 9
	if src[0]["a"] != 1 {
		t.Fatal("map copy shares backing map")
	}
	anyMap, err := CopyVal[map[string]any]([]map[string]any{{"k": "v", "n": 1}})
	if err != nil || anyMap[0]["k"] != "v" || anyMap[0]["n"] != 1 {
		t.Fatalf("map[string]any: %+v %v", anyMap, err)
	}
}

func TestCopyValNestedSlice(t *testing.T) {
	src := [][]int{{1, 2}, nil, {3}}
	got, err := CopyVal[[]int64](src)
	if err != nil || len(got) != 3 || got[0][1] != 2 || got[1] != nil || got[2][0] != 3 {
		t.Fatalf("[][]int→[][]int64: %+v %v", got, err)
	}
	// 嵌套 slice 副本独立
	same, err := CopyVal[[]int](src)
	if err != nil {
		t.Fatal(err)
	}
	same[0][0] = 9
	if src[0][0] != 1 {
		t.Fatal("nested slice copy shares backing array")
	}
}

func TestCopyValAny(t *testing.T) {
	src := []any{1, "s", copySrc{Name: "a"}, nil}
	got, err := CopyVal[any](src)
	if err != nil || len(got) != 4 {
		t.Fatalf("any→any: %+v %v", got, err)
	}
	if got[0] != 1 || got[1] != "s" || got[2].(copySrc).Name != "a" || got[3] != nil {
		t.Fatalf("any→any values: %+v", got)
	}
	// any 源 → 具体类型
	ints, err := CopyVal[int]([]any{1, 2})
	if err != nil || ints[0] != 1 || ints[1] != 2 {
		t.Fatalf("any→int: %+v %v", ints, err)
	}
}

func TestCopyValNilAndEmpty(t *testing.T) {
	got, err := CopyVal[copyDst]([]copySrc(nil))
	if err != nil || got != nil {
		t.Fatalf("nil src: %+v %v", got, err)
	}
	got, err = CopyVal[copyDst]([]copySrc{})
	if err != nil || got == nil || len(got) != 0 {
		t.Fatalf("empty src: %+v %v", got, err)
	}
}

func TestCopyValError(t *testing.T) {
	_, err := CopyVal[int]([]chan int{make(chan int)})
	if !errors.Is(err, ErrUnsupportedCopy) {
		t.Fatalf("want ErrUnsupportedCopy, got %v", err)
	}
}

func TestCopySingle(t *testing.T) {
	now := time.Now()
	d, err := Copy[copyDst](copySrc{Name: "a", Age: 3, At: now})
	if err != nil || d.Name != "a" || d.Age != 3 || !d.At.Equal(now) {
		t.Fatalf("struct→struct: %+v %v", d, err)
	}
	n, err := Copy[int64](42)
	if err != nil || n != 42 {
		t.Fatalf("int→int64: %v %v", n, err)
	}
	p, err := Copy[*copyDst](&copySrc{Name: "b"})
	if err != nil || p == nil || p.Name != "b" {
		t.Fatalf("*S→*D: %+v %v", p, err)
	}
	var nilPtr *copySrc
	z, err := Copy[copyDst](nilPtr)
	if err != nil || !reflect.DeepEqual(z, copyDst{}) {
		t.Fatalf("nil *S→D: %+v %v", z, err)
	}
}
