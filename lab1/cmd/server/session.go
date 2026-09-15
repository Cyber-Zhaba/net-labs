
import (
	"encoding/json"
	"io/fs"
)

type Request struct {
	Command Command         `json:"command"`
	Data    json.RawMessage `json:"data,omitempty"`
}

func handleList(s *session, req proto.ListRequest) (any, error) {
	entries, err := fs.ReadDir(s.root.FS(), req.Path)
	if err != nil {
		return nil, proto.Errorf("cannot read directory: %v", err)
	}
	names := make([]proto.Entry, 0, len(entries))
	for _, e := range entries {
		names = append(names, proto.Entry{Name: e.Name(), Dir: e.IsDir()})
	}
	return proto.ListResult{Entries: names}, nil
}

