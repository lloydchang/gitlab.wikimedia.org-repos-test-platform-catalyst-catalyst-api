package model

import (
	"encoding/json"
	"fmt"
)

// Utilities to handle dynamic JSON objects (i.e. without an associated schema/model)

type Object struct {
	ObjImpl
	Err error
}
type ObjImpl map[string]any

func AsObject(js json.RawMessage) Object {
	var obj ObjImpl
	err := json.Unmarshal(js, &obj)
	if err != nil {
		return Object{nil, err}
	}
	return Object{obj, nil}
}

func (obj Object) Exists(key string) bool {
	if obj.Err != nil {
		return false
	}

	_, ok := (obj.ObjImpl)[key]
	return ok
}

func (obj Object) Get(key string) Object {
	if obj.Err != nil {
		return obj
	}
	val, ok := (obj.ObjImpl)[key]
	if !ok {
		err := fmt.Errorf(`key "%s" does not exist`, key)
		return Object{nil, err}
	}

	switch typedVal := val.(type) {
	case map[string]any:
		return Object{typedVal, nil}
	default:
		err := fmt.Errorf(`tried to retrieve value "%v" of type "%T" as an object`, typedVal, typedVal)
		return Object{nil, err}
	}
}

func (obj Object) GetVal(key string) (string, error) {
	if obj.Err != nil {
		return "", obj.Err
	}
	val, ok := (obj.ObjImpl)[key]
	if !ok {
		err := fmt.Errorf(`key "%s" does not exist`, key)
		return "", err
	}

	switch value := val.(type) {
	case string:
		return value, nil
	default:
		err := fmt.Errorf(`tried to retrieve value "%v" of type "%T" as a string`, value, value)
		return "", err
	}
}

func (obj Object) Set(key string, val any) Object {
	if obj.Err != nil {
		return obj
	}

	switch value := val.(type) {
	case map[string]any, string:
		obj.ObjImpl[key] = value
		return obj
	default:
		err := fmt.Errorf(
			`tried to assign value "%v" of type "%T" but it is neither an object, nor a string`,
			value,
			value,
		)
		return Object{nil, err}
	}
}

// DeepMerge obj2 into obj1 (i.e. obj2 values take precedence)
func (obj1 Object) DeepMerge(obj2 Object) {
	if obj1.Err != nil || obj2.Err != nil {
		return
	}
	deepMerge(obj1.ObjImpl, obj2.ObjImpl)
}

func deepMerge(dst map[string]any, src map[string]any) {
	for key, val := range src {
		dstN, notDstLeaf := dst[key].(map[string]any)
		srcN, notSrcLeaf := val.(map[string]any)
		if notDstLeaf && notSrcLeaf {
			deepMerge(dstN, srcN)
		} else {
			dst[key] = val
		}
	}
}

func (obj1 Object) AsMap() map[string]interface{} {
	return obj1.ObjImpl
}
