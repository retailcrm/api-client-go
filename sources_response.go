package retailcrm

import (
	"encoding/json"
	"strconv"
)

// UnmarshalJSON accepts object and array validation errors returned by the API.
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
