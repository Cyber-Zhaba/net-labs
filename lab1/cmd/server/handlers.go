package server

import (
	"bytes"
	"encoding/json"
)

type handler func(*session, json.RawMessage) (any, error)

func typed[T any](fn func(*session, T) (any, error)) handler {
	return func(s *session, raw json.RawMessage) (any, error) {
		var payload T
		if len(raw) > 0 && string(raw) != "null" {
			dec := json.NewDecoder(bytes.NewReader(raw))
			dec.DisallowUnknownFields()
			if err := dec.Decode(&payload); err != nil {
				return nil, proto.Errorf("malformed data field: %v", err)
			}
		}
		if v, ok := any(&payload).(interface{ Validate() error }); ok {
			if err := v.Validate(); err != nil {
				return nil, err
			}
		}
		return fn(s, payload)
	}
}

var routes = map[proto.Command]handler{
	proto.CmdList: typed(handleList),
	proto.CmdQuit: typed(handleQuit),
}
