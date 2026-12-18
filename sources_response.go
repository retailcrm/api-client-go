package retailcrm

import (
	"encoding/json"
	"strconv"
)

// UnmarshalJSON accepts validation errors as either an object or an array.
// It decodes both formats into the existing map to preserve backward compatibility.
func (r *SourcesResponse) UnmarshalJSON(data []byte) error {
	type response SourcesResponse
	var wire struct {
		response
		Errors json.RawMessage `json:"errors"`
	}
	if err := json.Unmarshal(data, &wire); err != nil {
		return err
	}
	var fields map[string]string
	if len(wire.Errors) > 0 {
		if err := json.Unmarshal(wire.Errors, &fields); err != nil {
			var list []string
			if err := json.Unmarshal(wire.Errors, &list); err != nil {
				return err
			}
			fields = make(map[string]string, len(list))
			for i, value := range list {
				fields[strconv.Itoa(i)] = value
			}
		}
	}
	result := SourcesResponse(wire.response)
	result.Errors = fields
	*r = result
	return nil
}
