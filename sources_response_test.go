package retailcrm

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"testing"

	"gopkg.in/h2non/gock.v1"
)

func TestSourcesResponseCompatibility(t *testing.T) {
	for _, field := range []string{"failedSources"} {
		var response SourcesResponse
		if err := json.Unmarshal([]byte(`{"success":false,"errors":["invalid order"],"`+field+`":[{"source":"test"}]}`), &response); err != nil {
			t.Fatal(err)
		}
		if len(response.FailedSources) != 1 || response.Errors["0"] != "invalid order" {
			t.Fatalf("incorrect response: %#v", response)
		}
	}
}

func TestClient_SourcesUploadPartialResponse(t *testing.T) {
	for _, status := range []int{400, 460} {
		t.Run(http.StatusText(status), func(t *testing.T) {
			defer gock.Off()
			gock.New(crmURL).Post("/web-analytics/sources/upload").Reply(status).
				BodyString(`{"success":false,"errorMsg":"Sources are loaded with errors","errors":["invalid order"],"failedSources":[{"source":"test"}]}`)
			response, got, err := client().SourcesUpload([]Source{{Source: "test"}})
			if got != status || err == nil || !errors.Is(err, ErrGeneric) {
				t.Fatalf("status=%d error=%v", got, err)
			}
			if len(response.FailedSources) != 1 || response.Errors["0"] != "invalid order" {
				t.Fatalf("lost partial response: %#v", response)
			}
		})
	}
}

func TestSourcesResponseClientIDWireName(t *testing.T) {
	data, err := json.Marshal(Source{ClientID: "123"})
	if err != nil {
		t.Fatal(err)
	}
	var fields map[string]interface{}
	if err := json.Unmarshal(data, &fields); err != nil {
		t.Fatal(err)
	}
	if fields["clientId"] != "123" {
		t.Fatalf("incorrect client ID field: %s", data)
	}
	if _, exists := fields["client_id"]; exists {
		t.Fatal("legacy request field emitted")
	}
}

func TestClient_SourcesUploadUnrecognizedResponse(t *testing.T) {
	for _, tc := range []struct {
		name   string
		status int
		body   string
	}{
		{"validation dictionary", 400, `{"success":false,"errorMsg":"Validation error","errors":{"sources":"invalid"}}`},
		{"authorization", 401, `{"success":false,"errorMsg":"Wrong \"apiKey\" value."}`},
		{"malformed partial response", 460, `not JSON`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			defer gock.Off()
			gock.New(crmURL).Post("/web-analytics/sources/upload").Reply(tc.status).BodyString(tc.body)
			response, status, err := client().SourcesUpload([]Source{{Source: "test"}})
			if status != tc.status || err == nil {
				t.Fatalf("status=%d error=%v", status, err)
			}
			if tc.status == 401 && !errors.Is(err, ErrInvalidCredentials) {
				t.Fatalf("lost authorization category: %v", err)
			}
			if tc.name == "validation dictionary" && !errors.Is(err, ErrValidation) {
				t.Fatalf("lost validation category: %v", err)
			}
			if tc.name == "validation dictionary" && response.Errors["sources"] != "invalid" {
				t.Fatal("lost validation error")
			}
		})
	}
}

func TestClient_SourcesUploadClientIDRequest(t *testing.T) {
	defer gock.Off()
	values := url.Values{"sources": {`[{"source":"test","clientId":"123"}]`}}
	gock.New(crmURL).Post("/web-analytics/sources/upload").BodyString(values.Encode()).
		Reply(http.StatusCreated).BodyString(`{"success":true}`)
	response, status, err := client().SourcesUpload([]Source{{Source: "test", ClientID: "123"}})
	if err != nil || status != http.StatusCreated || !response.Success {
		t.Fatalf("status=%d error=%v", status, err)
	}
	if !gock.IsDone() {
		t.Fatal("expected request with clientId was not sent")
	}
}
