package model

import (
    "encoding/json"
    "fmt"
)

// Utilities to handle dynamic JSON objects (i.e. without an associated schema/model)

type JSON json.RawMessage
type Object struct {
    ObjImpl
    Err error
}
type ObjImpl map[string]any

func (js JSON) AsObject() Object {
    var obj ObjImpl
    err := json.Unmarshal(js, &obj)
    if err != nil {
        return Object{nil, err}
    }
    return Object{obj, nil}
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
