package proxy

import (
	"bytes"
	"encoding/json"
)

func jsonReader(v any) *bytes.Reader {
	data, _ := json.Marshal(v)
	return bytes.NewReader(data)
}
