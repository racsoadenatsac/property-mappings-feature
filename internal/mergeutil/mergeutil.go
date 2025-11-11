package mergeutil

import (
	"encoding/json"
	"errors"
	"reflect"
)

// Merge copies all non-zero (or non-nil) fields from src into dst.
//
// Behaviour summary:
//   - dst must be a non-nil pointer to a struct or map; src may be a value or pointer of the same kind.
//   - For structs, only exported fields are considered. For maps, keys are merged individually.
//   - Zero values in src (empty string, numeric zero, empty slice/map, nil pointer/interface, or structs for which IsZero returns true) are ignored so the existing value in dst is preserved. Boolean false is treated as a meaningful value and therefore overwrites the destination.
//   - Non-zero pointer/interface fields are dereferenced; if both sides are structs or maps the merge recurses so nested collections inherit the same rules.
func Merge(dst, src interface{}) error {
	destVal := reflect.ValueOf(dst)
	if destVal.Kind() != reflect.Ptr || destVal.IsNil() {
		return errors.New("mergeutil.Merge: dst must be a non-nil pointer")
	}
	destVal = destVal.Elem()

	srcVal := reflect.ValueOf(src)
	if srcVal.Kind() == reflect.Ptr {
		if srcVal.IsNil() {
			return nil
		}
		srcVal = srcVal.Elem()
	}

	if destVal.Kind() != srcVal.Kind() {
		return errors.New("mergeutil.Merge: dst and src must have the same kind")
	}

	switch destVal.Kind() {
	case reflect.Struct:
		if destVal.Type() != srcVal.Type() {
			return errors.New("mergeutil.Merge: dst and src must have the same type")
		}
		mergeStruct(destVal, srcVal)
	case reflect.Map:
		mergeMap(destVal, srcVal)
	default:
		return errors.New("mergeutil.Merge: unsupported kind " + destVal.Kind().String())
	}
	return nil
}

func mergeMap(dest, src reflect.Value) {
	if src.Kind() != reflect.Map {
		return
	}
	iter := src.MapRange()
	for iter.Next() {
		key := iter.Key()
		value := iter.Value()
		if shouldSkip(value) {
			continue
		}

		destValue := dest.MapIndex(key)
		if destValue.IsValid() {
			merged := mergeValue(destValue, value)
			dest.SetMapIndex(key, merged)
		} else {
			dest.SetMapIndex(key, cloneValue(value))
		}
	}
}

func mergeStruct(dest, src reflect.Value) {
	for i := 0; i < src.NumField(); i++ {
		fieldInfo := src.Type().Field(i)
		if fieldInfo.PkgPath != "" { // unexported
			continue
		}

		srcField := src.Field(i)
		if shouldSkip(srcField) {
			continue
		}

		destField := dest.Field(i)
		if !destField.CanSet() {
			continue
		}

		applyValue(destField, srcField)
	}
}

func applyValue(dest, src reflect.Value) {
	// Handle pointers and interfaces
	if src.Kind() == reflect.Interface {
		if src.IsNil() {
			return
		}
		src = src.Elem()
	}
	if src.Kind() == reflect.Ptr {
		if src.IsNil() {
			return
		}
		if dest.Kind() == reflect.Ptr {
			if src.Type().AssignableTo(dest.Type()) {
				dest.Set(src)
				return
			}
			if src.Type().ConvertibleTo(dest.Type()) {
				dest.Set(src.Convert(dest.Type()))
				return
			}
		}
		// Merge pointer into value (e.g., pointer to struct -> value struct)
		src = src.Elem()
	}

	switch {
	case dest.Kind() == reflect.Struct && src.Kind() == reflect.Struct:
		mergeStruct(dest, src)
	case dest.Kind() == reflect.Map && src.Kind() == reflect.Map:
		mergeMap(dest, src)
	case src.Type().AssignableTo(dest.Type()):
		dest.Set(src)
	case src.Type().ConvertibleTo(dest.Type()):
		dest.Set(src.Convert(dest.Type()))
	}
}

func mergeValue(dest, src reflect.Value) reflect.Value {
	if dest.Kind() == reflect.Ptr || dest.Kind() == reflect.Interface {
		if dest.IsNil() {
			return cloneValue(src)
		}
	}

	if dest.Kind() == reflect.Map && src.Kind() == reflect.Map {
		clone := cloneValue(dest)
		mergeMap(clone, src)
		return clone
	}

	if dest.Kind() == reflect.Struct && src.Kind() == reflect.Struct {
		clone := cloneValue(dest)
		mergeStruct(clone, src)
		return clone
	}

	if src.Type().AssignableTo(dest.Type()) {
		return cloneValue(src)
	}
	if src.Type().ConvertibleTo(dest.Type()) {
		converted := src.Convert(dest.Type())
		return cloneValue(converted)
	}
	return dest
}

func shouldSkip(v reflect.Value) bool {
	if !v.IsValid() {
		return true
	}

	switch v.Kind() {
	case reflect.Interface, reflect.Ptr:
		return v.IsNil()
	case reflect.Bool:
		return false
	case reflect.String:
		return v.Len() == 0
	case reflect.Slice, reflect.Map:
		return v.Len() == 0
	case reflect.Struct:
		return v.IsZero()
	default:
		return v.IsZero()
	}
}

// ApplyPatch marshals the provided patch payload and unmarshals it into dst.
//
// Any field omitted from the patch structure remains unchanged in dst, whereas fields present (even with explicit empty/zero values) overwrite the destination. Using pointer fields marked with `json:",omitempty"` allows callers to distinguish “leave as-is” (nil pointer) from “explicitly clear” (non-nil pointer to zero value).
func ApplyPatch(dst, patch interface{}) error {
	if patch == nil {
		return nil
	}

	data, err := json.Marshal(patch)
	if err != nil {
		return err
	}

	if len(data) == 0 || string(data) == "null" {
		return nil
	}

	return json.Unmarshal(data, dst)
}

func cloneValue(v reflect.Value) reflect.Value {
	if !v.IsValid() {
		return v
	}

	switch v.Kind() {
	case reflect.Interface:
		if v.IsNil() {
			return v
		}
		newVal := cloneValue(v.Elem())
		clone := reflect.New(newVal.Type()).Elem()
		clone.Set(newVal)
		return clone
	case reflect.Ptr:
		if v.IsNil() {
			return v
		}
		elem := cloneValue(v.Elem())
		ptr := reflect.New(elem.Type())
		ptr.Elem().Set(elem)
		return ptr
	case reflect.Struct:
		clone := reflect.New(v.Type()).Elem()
		clone.Set(v)
		return clone
	case reflect.Slice:
		if v.IsNil() {
			return v
		}
		clone := reflect.MakeSlice(v.Type(), v.Len(), v.Len())
		reflect.Copy(clone, v)
		return clone
	case reflect.Map:
		if v.IsNil() {
			return v
		}
		clone := reflect.MakeMapWithSize(v.Type(), v.Len())
		iter := v.MapRange()
		for iter.Next() {
			clone.SetMapIndex(iter.Key(), cloneValue(iter.Value()))
		}
		return clone
	default:
		clone := reflect.New(v.Type()).Elem()
		clone.Set(v)
		return clone
	}
}
