package service

import (
	"errors"
	"fmt"
	"reflect"

	"github.com/jinzhu/copier"
)

// ErrUnsupportedCopy 表示源/目标类型组合不受支持。
var ErrUnsupportedCopy = errors.New("unsupported copy")

// CopyVal 将 src 逐元素复制为新的 []D 切片并返回。
// D 显式指定、S 自动推断，例如：
//
//	resps, err := service.CopyVal[model.TaskResp](tasks)
//
// 元素支持 struct、指针、map、slice、基础类型、接口，详见 Copy。
// src 为 nil 时返回 nil；出错时返回 nil 并携带元素下标。
func CopyVal[D any, S any](src []S) ([]D, error) {
	if src == nil {
		return nil, nil
	}
	dst := make([]D, 0, len(src))
	for i := range src {
		d, err := Copy[D](src[i])
		if err != nil {
			return nil, err
		}
		dst = append(dst, d)
	}
	return dst, nil
}

// Copy 将单个值 src 复制为类型 D。支持的类型：
//   - 基础类型（int/float/string/bool 等）：同类型直接赋值，可转换类型互转（如 int→int64）
//   - struct：同类型直接赋值；不同类型走 copier 按字段名映射（含 *struct→struct）
//   - 指针：*S→*D、*S→D、S→*D 任意组合，nil 安全（nil 指针复制后仍为 nil/零值）
//   - slice/map：递归复制容器，元素/键值类型可以不同（如 []int→[]int64）
//   - 接口：源的动态类型可赋值给目标接口时直接装入（如任意类型→any）
//
// 注意：struct 字段复制为浅拷贝（与 copier 默认行为一致），
// 嵌套的指针/slice/map 字段仍共享底层数据。
func Copy[D any, S any](src S) (D, error) {
	var dst D
	if err := copyValue(reflect.ValueOf(&dst).Elem(), reflect.ValueOf(src)); err != nil {
		var zero D
		return zero, err
	}
	return dst, nil
}

// copyValue 将 src 复制到可寻址的 dst，按类型分派。
func copyValue(dst, src reflect.Value) error {
	if !src.IsValid() {
		return nil // nil 源 → 目标保持零值
	}
	// 解开源端接口，取动态值
	for src.Kind() == reflect.Interface {
		if src.IsNil() {
			return nil
		}
		src = src.Elem()
	}

	switch {
	case dst.Kind() == reflect.Interface:
		if src.Type().AssignableTo(dst.Type()) {
			dst.Set(src)
			return nil
		}

	case dst.Kind() == reflect.Ptr:
		if src.Kind() == reflect.Ptr && src.IsNil() {
			return nil // nil 指针 → nil 指针
		}
		if dst.IsNil() {
			dst.Set(reflect.New(dst.Type().Elem()))
		}
		return copyValue(dst.Elem(), src)

	case src.Kind() == reflect.Ptr && src.IsNil():
		return nil // nil 指针源 → 目标零值

	case src.Kind() == reflect.Slice && dst.Kind() == reflect.Slice:
		return copySlice(dst, src)

	case src.Kind() == reflect.Map && dst.Kind() == reflect.Map:
		return copyMap(dst, src)

	case src.Type().AssignableTo(dst.Type()):
		dst.Set(src) // 同类型基础类型/struct 等
		return nil

	case isBasicKind(src.Kind()) && src.Type().ConvertibleTo(dst.Type()):
		dst.Set(src.Convert(dst.Type())) // 基础类型互转
		return nil

	default:
		// 不同类型 struct（含指针源）交给 copier 做字段映射。
		// copier 对不支持的组合会静默跳过，这里先校验避免“假成功”。
		t := src.Type()
		for t.Kind() == reflect.Ptr {
			t = t.Elem()
		}
		if t.Kind() == reflect.Struct && dst.Kind() == reflect.Struct {
			return copier.Copy(dst.Addr().Interface(), src.Interface())
		}
	}
	return fmt.Errorf("%w: %s -> %s", ErrUnsupportedCopy, src.Type(), dst.Type())
}

// copySlice 递归复制 slice，支持元素类型不同，错误带下标。
func copySlice(dst, src reflect.Value) error {
	if src.IsNil() {
		return nil
	}
	out := reflect.MakeSlice(dst.Type(), src.Len(), src.Len())
	for i := 0; i < src.Len(); i++ {
		if err := copyValue(out.Index(i), src.Index(i)); err != nil {
			return fmt.Errorf("slice index %d: %w", i, err)
		}
	}
	dst.Set(out)
	return nil
}

// copyMap 递归复制 map，键和值分别按类型复制。
func copyMap(dst, src reflect.Value) error {
	if src.IsNil() {
		return nil
	}
	out := reflect.MakeMapWithSize(dst.Type(), src.Len())
	iter := src.MapRange()
	for iter.Next() {
		key := reflect.New(dst.Type().Key()).Elem()
		if err := copyValue(key, iter.Key()); err != nil {
			return fmt.Errorf("map key: %w", err)
		}
		val := reflect.New(dst.Type().Elem()).Elem()
		if err := copyValue(val, iter.Value()); err != nil {
			return fmt.Errorf("map key %v: %w", iter.Key().Interface(), err)
		}
		out.SetMapIndex(key, val)
	}
	dst.Set(out)
	return nil
}

func isBasicKind(k reflect.Kind) bool {
	switch k {
	case reflect.Bool,
		reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64,
		reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr,
		reflect.Float32, reflect.Float64,
		reflect.Complex64, reflect.Complex128,
		reflect.String:
		return true
	}
	return false
}
