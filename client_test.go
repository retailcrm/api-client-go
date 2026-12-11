package retailcrm

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/ioutil"
	"log"
	"math/rand"
	"net/http"
	"net/url"
	"os"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/retailcrm/api-client-go/v2/constant"

	"github.com/google/go-querystring/query"

	"github.com/stretchr/testify/assert"

	"github.com/joho/godotenv"
	gock "gopkg.in/h2non/gock.v1"
)

const prefix = "/api/v5"

func TestMain(m *testing.M) {
	err := godotenv.Load(".env")
	if err != nil {
		log.Fatal("Error loading .env file")
	}

	os.Exit(m.Run())
}

func init() {
	r = rand.New(rand.NewSource(time.Now().UnixNano()))
}

var (
	r        *rand.Rand // Rand for this package.
	user, _  = strconv.Atoi(os.Getenv("RETAILCRM_USER"))
	statuses = map[int]bool{http.StatusOK: true, http.StatusCreated: true}
	crmURL   = os.Getenv("RETAILCRM_URL")
	badURL   = "https://qwertypoiu.retailcrm.pro"

	statusFail  = "FailTest: status < 400"
	successFail = "FailTest: Success == true"
	codeFail    = "test-12345"
	iCodeFail   = 123123
)

func RandomString(strlen int) string {
	const chars = "abcdefghijklmnopqrstuvwxyz0123456789"
	result := make([]byte, strlen)

	for i := range result {
		result[i] = chars[r.Intn(len(chars))]
	}

	return string(result)
}

func client() *Client {
	c := New(crmURL, os.Getenv("RETAILCRM_KEY"))
	c.Debug = true
	return c
}

func clientReal() *Client {
	transport := http.DefaultTransport
	if transport != gock.NativeTransport {
		transport = gock.NativeTransport
	}
	return client().WithHTTPClient(&http.Client{Transport: transport, Timeout: time.Second})
}

func badurlclient() *Client {
	return New(badURL, os.Getenv("RETAILCRM_KEY"))
}

func TestBaseURLTrimmed(t *testing.T) {
	c1 := New("https://test.retailcrm.pro", "key")
	c2 := New("https://test.retailcrm.pro/", "key")
	c3 := New("https://test.retailcrm.pro////", "key")

	assert.Equal(t, c1.URL, c2.URL)
	assert.Equal(t, c1.URL, c3.URL)
}

func TestGetRequestWithRateLimiter(t *testing.T) {
	t.Run("Basic 404 response", func(t *testing.T) {
		c := client()

		defer gock.OffAll()

		gock.New(crmURL).
			Get("/api/v5/fake-method").
			Reply(404).
			BodyString(`{"success": false, "errorMsg" : "Method not found"}`)

		_, status, _ := c.GetRequest("/fake-method")

		assert.Equal(t, http.StatusNotFound, status)
	})

	t.Run("Rate limiter respects configured RPS", func(t *testing.T) {
		c := client()
		c.EnableRateLimiter(1)

		defer gock.OffAll()

		numRequests := 5

		for i := 0; i < numRequests; i++ {
			gock.New(crmURL).
				Get("/api/v5/test-method").
				Reply(200).
				BodyString(`{"success": true}`)
		}

		start := time.Now()
		for i := 0; i < numRequests; i++ {
			_, status, err := c.GetRequest("/test-method")
			require.NoErrorf(t, err, "Request %d failed: %v", i, err)
			require.Equal(t, http.StatusOK, status, "Request %d returned non-200 status", i)
		}

		elapsed := time.Since(start)
		minExpectedTime := time.Duration(numRequests-1) * time.Second / 10
		assert.GreaterOrEqualf(t, elapsed, minExpectedTime,
			"Rate limiter not working correctly. Expected minimum time %v, got %v",
			minExpectedTime, elapsed)

		assert.True(t, gock.IsDone(), "Not all mocked requests were consumed")
	})

	t.Run("Rate limiter respects telephony endpoint RPS", func(t *testing.T) {
		c := client()
		c.EnableRateLimiter(1)

		defer gock.OffAll()

		numRequests := 5

		for i := 0; i < numRequests; i++ {
			gock.New(crmURL).
				Get("/api/v5/telephony/test-call").
				Reply(200).
				BodyString(`{"success": true}`)
		}

		start := time.Now()

		for i := 0; i < numRequests; i++ {
			_, status, err := c.GetRequest("/telephony/test-call")
			require.NoErrorf(t, err, "Request %d failed: %v", i, err)
			require.Equal(t, http.StatusOK, status, "Request %d returned non-200 status", i)
		}

		elapsed := time.Since(start)
		minExpectedTime := time.Duration(numRequests-1) * time.Second / 40
		assert.GreaterOrEqualf(t, elapsed, minExpectedTime,
			"Rate limiter not working correctly for telephony. Expected minimum time %v, got %v",
			minExpectedTime, elapsed)

		assert.True(t, gock.IsDone(), "Not all mocked requests were consumed")
	})

	t.Run("Rate limiter retries on 503 responses", func(t *testing.T) {
		c := client()
		c.EnableRateLimiter(3)
		c.Debug = true

		defer gock.OffAll()

		gock.New(crmURL).
			Get("/api/v5/retry-test").
			Reply(503).
			BodyString(`{"success": false, "errorMsg": "Rate limit exceeded"}`)

		gock.New(crmURL).
			Get("/api/v5/retry-test").
			Reply(503).
			BodyString(`{"success": false, "errorMsg": "Rate limit exceeded"}`)

		gock.New(crmURL).
			Get("/api/v5/retry-test").
			Reply(200).
			BodyString(`{"success": true}`)

		_, status, err := c.GetRequest("/retry-test")

		require.NoErrorf(t, err, "Request failed despite retries: %v", err)
		assert.Equal(t, http.StatusOK, status, "Expected successful response after retries")
		assert.True(t, gock.IsDone(), "Not all expected requests were made")
	})

	t.Run("Rate limiter gives up after max attempts", func(t *testing.T) {
		c := client()
		c.EnableRateLimiter(3)

		defer gock.OffAll()

		for i := 0; i < 3; i++ {
			gock.New(crmURL).
				Get("/api/v5/retry-test").
				Reply(503).
				BodyString(`{"success": false, "errorMsg": "Rate limit exceeded"}`)
		}

		_, status, err := c.GetRequest("/retry-test")

		assert.Equal(t, http.StatusServiceUnavailable, status,
			"Expected status 503 after max retries, got %d", status)
		assert.Error(t, err, "Expected error after max retries")

		if err != nil {
			assert.Contains(t, err.Error(), "rate limit",
				"Expected rate limit error, got: %v", err)
		}

		assert.True(t, gock.IsDone(), "Not all mocked requests were consumed")
	})
}

func TestPostRequest(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Post("/api/v5/fake-method").
		Reply(404).
		BodyString(`{"success": false, "errorMsg" : "Method not found"}`)

	_, status, _ := c.PostRequest("/fake-method", url.Values{})

	if status != http.StatusNotFound {
		t.Fail()
	}
}

func TestClient_ApiVersionsVersions(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/api/api-versions").
		Reply(200).
		BodyString(`{"success": true, "versions" : ["1.0", "4.0", "3.0", "4.0", "5.0"]}`)

	data, _, err := c.APIVersions()
	if err != nil {
		t.Errorf("%v", err.Error())
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_ApiVersionsVersionsBadUrl(t *testing.T) {
	c := badurlclient()

	defer gock.Off()

	gock.New(badURL).
		Get("/api/api-versions").
		Reply(400).
		BodyString(`{"success": false, "errorMsg" : "Account does not exist"}`)

	data, _, err := c.APIVersions()
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Logf("%v", err)
	}
}

func TestClient_ApiCredentialsCredentialsBadKey(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/credentials").
		Reply(403).
		BodyString(`{"success": false, "errorMsg": "Wrong \"apiKey\" value"}`)

	c := client()

	data, _, err := c.APICredentials()
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Logf("%v", err)
	}
}

func TestClient_ApiCredentialsCredentials(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/credentials").
		Reply(200).
		BodyString(`{"success": true}`)

	c := client()

	data, _, err := c.APICredentials()
	if err != nil {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_APISystemInfo(t *testing.T) {
	defer gock.Off()

	r := SystemInfoResponse{
		Success:       true,
		SystemVersion: "8.7.77",
		PublicURL:     crmURL,
		TechnicalURL:  fmt.Sprintf("https://%s.io", RandomString(30)),
	}

	data, err := json.Marshal(r)
	if err != nil {
		t.Errorf("%v", err)
	}

	gock.New(crmURL).
		Get("/api/system-info").
		Reply(200).
		BodyString(string(data))

	c := client()
	res, s, e := c.APISystemInfo()
	if e != nil {
		t.Errorf("%v", e)
	}

	assert.Equal(t, s, 200)
	assert.Equal(t, crmURL, res.PublicURL)
	assert.Contains(t, res.TechnicalURL, ".io")
}

func TestClient_CustomersCustomers(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/v5/customers").
		MatchParam("filter[city]", "Москва").
		MatchParam("page", "3").
		Reply(200).
		BodyString(`{"success": true}`)

	c := client()

	data, status, err := c.Customers(CustomersRequest{
		Filter: CustomersFilter{
			City: "Москва",
		},
		Page: 3,
	})

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Logf("%v", err)
	}

	if data.Success != true {
		t.Logf("%v", err)
	}
}

func TestClient_CustomersCustomers_Fail(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/v5/customers").
		MatchParam("filter[ids][]", codeFail).
		Reply(400).
		BodyString(`{"success": false,"errorMsg": "Internal Server Error"}`)

	c := client()

	data, _, err := c.Customers(CustomersRequest{
		Filter: CustomersFilter{
			Ids: []string{codeFail},
		},
	})

	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_CustomerChange(t *testing.T) {
	c := client()

	f := Customer{
		FirstName:  "Понтелей",
		LastName:   "Турбин",
		Patronymic: "Аристархович",
		ExternalID: RandomString(8),
		Email:      fmt.Sprintf("%s@example.com", RandomString(8)),
		Address: &Address{
			City:     "Москва",
			Street:   "Кутузовский",
			Building: "14",
		},
		Tags: []Tag{
			{"first", "#3e89b6", false},
			{"second", "#ffa654", false},
		},
	}

	defer gock.Off()

	str, _ := json.Marshal(f)

	p := url.Values{
		"customer": {string(str)},
	}

	gock.New(crmURL).
		Post("/api/v5/customers/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true, "id": 123}`)

	cr, sc, err := c.CustomerCreate(f)
	if err != nil {
		t.Errorf("%v", err)
	}

	if sc != http.StatusCreated {
		t.Errorf("%v", err)
	}

	if cr.Success != true {
		t.Errorf("%v", err)
	}

	f.ID = cr.ID
	f.Vip = true

	str, _ = json.Marshal(f)

	p = url.Values{
		"by":       {string(ByID)},
		"customer": {string(str)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/customers/%v/edit", cr.ID)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	ed, se, err := c.CustomerEdit(f, ByID)
	if err != nil {
		t.Errorf("%v", err)
	}

	if se != http.StatusOK {
		t.Errorf("%v", err)
	}

	if ed.Success != true {
		t.Errorf("%v", err)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/api/v5/customers/%v", f.ExternalID)).
		MatchParam("by", ByExternalID).
		Reply(200).
		BodyString(`{
			"success": true, 
			"customer": {
				"tags": [
					{
						"name": "first",
						"color": "#3e89b6",
						"attached": false
					},
					{
						"name": "second",
						"color": "#ffa654",
						"attached": false
					}
				]
			}
		}`)

	data, _, err := c.Customer(f.ExternalID, ByExternalID, "")
	if err != nil {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if !reflect.DeepEqual(data.Customer.Tags, f.Tags) {
		t.Errorf("%v", err)
	}
}

func TestClient_CustomerChange_Fail(t *testing.T) {
	c := client()

	f := Customer{
		FirstName: "Понтелей",
	}

	defer gock.Off()

	str, _ := json.Marshal(f)

	p := url.Values{
		"customer": {string(str)},
	}

	gock.New(crmURL).
		Post("/api/v5/customers/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Parameter 'externalId' in 'customer' is missing"}`)

	cr, sc, err := c.CustomerCreate(f)
	if err == nil {
		t.Error("Error must be return")
	}

	if sc < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if cr.Success != false {
		t.Error(successFail)
	}

	f.ID = cr.ID
	f.Vip = true

	str, _ = json.Marshal(f)

	p = url.Values{
		"by":       {string(ByID)},
		"customer": {string(str)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/customers/%v/edit", cr.ID)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Not found"}`)

	ed, se, err := c.CustomerEdit(f, ByID)
	if err == nil {
		t.Error("Error must be return")
	}

	if se < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if ed.Success != false {
		t.Error(successFail)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/api/v5/customers/%v", codeFail)).
		MatchParam("by", ByExternalID).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Not found"}`)

	data, _, err := c.Customer(codeFail, ByExternalID, "")
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_CustomerSubscriptions(t *testing.T) {
	c := client()

	defer gock.Off()

	subscriptions := []CustomerSubscriptionEdit{
		{
			Channel:      "email",
			Subscription: "news",
			Active:       false,
			MessageID:    123,
		},
		{
			Channel: "sms",
			Active:  true,
		},
	}

	str, _ := json.Marshal(subscriptions)

	p := url.Values{
		"by":            {ByExternalID},
		"site":          {"site"},
		"subscriptions": {string(str)},
	}

	gock.New(crmURL).
		Post("/api/v5/customers/customer-ext-id/subscriptions").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.CustomerSubscriptions("customer-ext-id", ByExternalID, subscriptions, "site")
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CustomerSubscriptions_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	subscriptions := []CustomerSubscriptionEdit{{
		Channel: "email",
		Active:  false,
	}}

	str, _ := json.Marshal(subscriptions)

	p := url.Values{
		"by":            {ByID},
		"subscriptions": {string(str)},
	}

	gock.New(crmURL).
		Post("/api/v5/customers/123/subscriptions").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	data, status, err := c.CustomerSubscriptions("123", ByID, subscriptions)
	if err == nil {
		t.Error("Error must be return")
	}

	if status < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_CustomersUpload(t *testing.T) {
	c := client()
	customers := make([]Customer, 3)

	for i := range customers {
		customers[i] = Customer{
			FirstName:  fmt.Sprintf("Name_%s", RandomString(8)),
			LastName:   fmt.Sprintf("Test_%s", RandomString(8)),
			ExternalID: RandomString(8),
			Email:      fmt.Sprintf("%s@example.com", RandomString(8)),
		}
	}

	defer gock.Off()

	str, _ := json.Marshal(customers)

	p := url.Values{
		"customers": {string(str)},
	}

	gock.New(crmURL).
		Post("/api/v5/customers/upload").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{
			"success": true,
			"uploadedCustomers": [
				{
					"id": 136
				}
			],
			"failedCustomers": []
		}`)

	data, status, err := c.CustomersUpload(customers)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	assert.Equal(t, 136, data.UploadedCustomers[0].ID)
}

func TestClient_CustomersUpload_Fail(t *testing.T) {
	c := client()

	customers := []Customer{{ExternalID: strconv.Itoa(iCodeFail)}, {FirstName: "John"}}

	defer gock.Off()

	str, _ := json.Marshal(customers)
	p := url.Values{
		"customers": {string(str)},
	}

	gock.New(crmURL).
		Post("/api/v5/customers/upload").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(460).
		BodyString(fmt.Sprintf(`{
			"success": false,
			"uploadedCustomers": [
				{
					"id": 132
				}
			],
			"failedCustomers": [
				{
					"externalId": "%d"
				}
			],
			"errorMsg": "Customers are loaded with errors",
			"errors": {
				"managerId": "Something went wrong"
			}
		}`, iCodeFail))

	data, status, err := c.CustomersUpload(customers)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}

	assert.Equal(t, 132, data.UploadedCustomers[0].ID)
	assert.Equal(t, HTTPStatusUnknown, status)
	assert.Equal(t, fmt.Sprintf("%d", iCodeFail), data.FailedCustomers[0].ExternalID)
	assert.Equal(t, "Customers are loaded with errors", err.Error())
	assert.Equal(t, "Something went wrong", err.(APIError).Errors()["managerId"]) //nolint:errorlint
}

func TestClient_CustomersPushTokensBatch(t *testing.T) {
	defer gock.Off()

	pushTokens := []PushTokenInput{{
		Customer:   PushTokenCustomer{ExternalID: "customer-1", Site: "main"},
		FID:        "firebase-installation-id",
		Type:       "firebase-project",
		DeviceType: "android",
		Categories: []string{"news"},
	}}
	pushTokensJSON, err := json.Marshal(pushTokens)
	require.NoError(t, err)

	p := url.Values{pushTokensParameter: {string(pushTokensJSON)}}

	gock.New(crmURL).
		Post(prefix + "/customers/push-tokens/batch").
		BodyString(p.Encode()).
		Reply(http.StatusOK).
		JSON(`{
			"success": true,
			"pushTokens": [{
				"id": 123,
				"customer": {"externalId": "customer-1"},
				"fid": "firebase-installation-id",
				"type": "firebase-project",
				"deviceType": "android",
				"categories": [{"id": 1, "name": "News", "code": "news", "active": true}]
			}]
		}`)

	resp, status, err := client().CustomersPushTokensBatch(pushTokens)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.True(t, resp.Success)
	require.Len(t, resp.PushTokens, 1)
	assert.Equal(t, 123, resp.PushTokens[0].ID)
	assert.Equal(t, "firebase-installation-id", resp.PushTokens[0].FID)
	require.Len(t, resp.PushTokens[0].Categories, 1)
	assert.Equal(t, "news", resp.PushTokens[0].Categories[0].Code)
}

func TestClient_CustomersPushTokensBatchFail(t *testing.T) {
	defer gock.Off()

	pushTokens := []PushTokenInput{{
		Customer:   PushTokenCustomer{ID: 123},
		FID:        "firebase-installation-id",
		Type:       "firebase-project",
		DeviceType: "ios",
	}}
	pushTokensJSON, err := json.Marshal(pushTokens)
	require.NoError(t, err)

	p := url.Values{pushTokensParameter: {string(pushTokensJSON)}}

	gock.New(crmURL).
		Post(prefix + "/customers/push-tokens/batch").
		BodyString(p.Encode()).
		Reply(http.StatusBadRequest).
		JSON(`{"success":false,"errorMsg":"Invalid push token"}`)

	resp, status, err := client().CustomersPushTokensBatch(pushTokens)
	require.Error(t, err)
	assert.Equal(t, http.StatusBadRequest, status)
	assert.False(t, resp.Success)
}

func TestClient_CustomersCombine(t *testing.T) {
	c := client()

	defer gock.Off()

	customers := []Customer{{ID: 1}, {ID: 2}}
	resultCustomer := Customer{ID: 3}

	jr, _ := json.Marshal(&customers)
	combineJSONOut, _ := json.Marshal(&resultCustomer)

	p := url.Values{
		"customers":      {string(jr)},
		"resultCustomer": {string(combineJSONOut)},
	}

	gock.New(crmURL).
		Post("/customers/combine").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.CustomersCombine(customers, resultCustomer)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CustomersCombine_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	customers := []Customer{{}, {}}
	resultCustomer := Customer{}

	jr, _ := json.Marshal(&customers)
	combineJSONOut, _ := json.Marshal(&resultCustomer)

	p := url.Values{
		"customers":      {string(jr)},
		"resultCustomer": {string(combineJSONOut)},
	}

	gock.New(crmURL).
		Post("/customers/combine").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Invalid input parameters"}`)

	data, _, err := c.CustomersCombine([]Customer{{}, {}}, Customer{})
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_CustomersFixExternalIds(t *testing.T) {
	c := client()

	customers := []IdentifiersPair{{
		ID:         123,
		ExternalID: RandomString(8),
	}}

	defer gock.Off()

	jr, _ := json.Marshal(&customers)

	p := url.Values{
		"customers": {string(jr)},
	}

	gock.New(crmURL).
		Post("/customers/fix-external-ids").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	fx, fe, err := c.CustomersFixExternalIds(customers)
	if err != nil {
		t.Errorf("%v", err)
	}

	if fe != http.StatusOK {
		t.Errorf("%v", err)
	}

	if fx.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CustomersFixExternalIds_Fail(t *testing.T) {
	c := client()

	customers := []IdentifiersPair{{ExternalID: RandomString(8)}}

	defer gock.Off()

	jr, _ := json.Marshal(&customers)

	p := url.Values{
		"customers": {string(jr)},
	}

	gock.New(crmURL).
		Post("/customers/fix-external-ids").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters", "ErrorsList": {"id": "ID must be an integer"}}`)

	data, _, err := c.CustomersFixExternalIds(customers)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_CustomersHistory(t *testing.T) {
	c := client()
	f := CustomersHistoryRequest{
		Filter: CustomersHistoryFilter{
			SinceID: 20,
		},
	}
	defer gock.Off()

	gock.New(crmURL).
		Get("/customers/history").
		MatchParam("filter[sinceId]", "20").
		Reply(200).
		BodyString(`{"success": true, "history": [{"id": 1}]}`)

	data, status, err := c.CustomersHistory(f)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if len(data.History) == 0 {
		t.Errorf("%v", "Empty history")
	}
}

func TestClient_CustomersHistory_Fail(t *testing.T) {
	c := client()
	f := CustomersHistoryRequest{
		Filter: CustomersHistoryFilter{
			StartDate: "2020-13-12",
		},
	}

	defer gock.Off()

	gock.New(crmURL).
		Get("/customers/history").
		MatchParam("filter[startDate]", "2020-13-12").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters", "ErrorsList": {"children[startDate]": "Значение недопустимо."}}`)

	data, _, err := c.CustomersHistory(f)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_CorporateCustomersList(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/v5/customers-corporate").
		MatchParam("filter[city]", "Москва").
		MatchParam("filter[contactIds][]", "101").
		MatchParam("filter[contactIds][]", "202").
		MatchParam("page", "3").
		Reply(200).
		BodyString(`{"success":true,"pagination":{"limit":20,"totalCount":1,"currentPage":3,"totalPageCount":1}}`)

	c := client()

	data, status, err := c.CorporateCustomers(CorporateCustomersRequest{
		Filter: CorporateCustomersFilter{
			City:       "Москва",
			ContactIDs: []int{101, 202},
		},
		Page: 3,
	})

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Logf("%v", err)
	}

	if data.Success != true {
		t.Logf("%v", err)
	}
}

func TestClient_CorporateCustomersCreate(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Post("/api/v5/customers-corporate/create").
		Reply(201).
		BodyString(`{"success":true,"id":2344}`)

	c := client()
	customer := CorporateCustomer{
		ExternalID:         "ext-id",
		Nickname:           "Test Customer",
		Vip:                true,
		Bad:                false,
		CustomFields:       nil,
		PersonalDiscount:   10,
		DiscountCardNumber: "1234567890",
		Source: &Source{
			Source:   "source",
			Medium:   "medium",
			Campaign: "campaign",
			Keyword:  "keyword",
			Content:  "content",
		},
		Companies: []Company{
			{
				IsMain:     true,
				ExternalID: "company-ext-id",
				Active:     true,
				Name:       "name",
				Brand:      "brand",
				Site:       "https://retailcrm.pro",
				Contragent: &Contragent{
					ContragentType: "legal-entity",
					LegalName:      "Legal Name",
					LegalAddress:   "Legal Address",
					INN:            "000000000",
					OKPO:           "000000000",
					KPP:            "000000000",
					OGRN:           "000000000",
					BIK:            "000000000",
					Bank:           "bank",
					BankAddress:    "bankAddress",
					CorrAccount:    "corrAccount",
					BankAccount:    "bankAccount",
				},
				Address: &IdentifiersPair{
					ID:         0,
					ExternalID: "ext-addr-id",
				},
				CustomFields: nil,
			},
		},
		Addresses: []CorporateCustomerAddress{
			{
				Index:        "123456",
				CountryISO:   "RU",
				Region:       "Russia",
				RegionID:     0,
				City:         "Moscow",
				CityID:       0,
				CityType:     "city",
				Street:       "Pushkinskaya",
				StreetID:     0,
				StreetType:   "street",
				Building:     "",
				Flat:         "",
				IntercomCode: "",
				Floor:        0,
				Block:        0,
				House:        "",
				Housing:      "",
				Metro:        "",
				Notes:        "",
				Text:         "",
				ExternalID:   "ext-addr-id",
				Name:         "Main Address",
			},
		},
	}

	data, status, err := c.CorporateCustomerCreate(customer, "site")

	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusCreated {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CorporateCustomersFixExternalIds(t *testing.T) {
	c := client()

	customers := []IdentifiersPair{{
		ID:         123,
		ExternalID: RandomString(8),
	}}

	defer gock.Off()

	jr, _ := json.Marshal(&customers)

	p := url.Values{
		"customersCorporate": {string(jr)},
	}

	gock.New(crmURL).
		Post("/customers-corporate/fix-external-ids").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	fx, fe, err := c.CorporateCustomersFixExternalIds(customers)
	if err != nil {
		t.Errorf("%v", err)
	}

	if fe != http.StatusOK {
		t.Errorf("%v", err)
	}

	if fx.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CorporateCustomersFixExternalIds_Fail(t *testing.T) {
	c := client()

	customers := []IdentifiersPair{{ExternalID: RandomString(8)}}

	defer gock.Off()

	jr, _ := json.Marshal(&customers)

	p := url.Values{
		"customersCorporate": {string(jr)},
	}

	gock.New(crmURL).
		Post("/customers-corporate/fix-external-ids").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters", "ErrorsList": {"id": "ID must be an integer"}}`)

	data, _, err := c.CorporateCustomersFixExternalIds(customers)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_CorporateCustomersHistory(t *testing.T) {
	c := client()
	f := CorporateCustomersHistoryRequest{
		Filter: CorporateCustomersHistoryFilter{
			SinceID: 20,
		},
	}
	defer gock.Off()

	gock.New(crmURL).
		Get("/customers-corporate/history").
		MatchParam("filter[sinceId]", "20").
		Reply(200).
		BodyString(`{"success": true, "history": [{"id": 1}]}`)

	data, status, err := c.CorporateCustomersHistory(f)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if len(data.History) == 0 {
		t.Errorf("%v", "Empty history")
	}
}

func TestClient_CorporateCustomersHistory_Fail(t *testing.T) {
	c := client()
	f := CorporateCustomersHistoryRequest{
		Filter: CorporateCustomersHistoryFilter{
			StartDate: "2020-13-12",
		},
	}

	defer gock.Off()

	gock.New(crmURL).
		Get("/customers-corporate/history").
		MatchParam("filter[startDate]", "2020-13-12").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters", "ErrorsList": {"children[startDate]": "Значение недопустимо."}}`)

	data, _, err := c.CorporateCustomersHistory(f)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_CorporateCustomersNotes(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/v5/customers-corporate/notes").
		MatchParam("filter[text]", "sample").
		Reply(200).
		BodyString(`
		{
		  "success": true,
		  "pagination": {
		    "limit": 20,
		    "totalCount": 1,
		    "currentPage": 1,
		    "totalPageCount": 1
		  },
		  "notes": [
		    {
		      "customer": {
		        "site": "site",
		        "id": 2346,
		        "externalId": "ext-id",
		        "type": "customer_corporate"
		      },
		      "managerId": 24,
		      "id": 106,
		      "text": "<p>sample text</p>",
		      "createdAt": "2019-10-15 17:08:59"
		    }
		  ]
		}
		`)

	c := client()

	data, status, err := c.CorporateCustomersNotes(CorporateCustomersNotesRequest{
		Filter: CorporateCustomersNotesFilter{
			Text: "sample",
		},
	})

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if data.Notes[0].Text != "<p>sample text</p>" {
		t.Errorf("invalid note text")
	}
}

func TestClient_CorporateCustomerNoteCreate(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Post("/customers-corporate/notes/create").
		Reply(201).
		BodyString(`{"success":true,"id":1}`)

	data, status, err := c.CorporateCustomerNoteCreate(CorporateCustomerNote{
		Text: "another note",
		Customer: &IdentifiersPair{
			ID: 1,
		},
	}, "site")

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if data.ID != 1 {
		t.Error("invalid note id")
	}
}

func TestClient_CorporateCustomerNoteDelete(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Post("/customers-corporate/notes/1/delete").
		Reply(200).
		BodyString(`{"success":true}`)

	data, status, err := c.CorporateCustomerNoteDelete(1)

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CorporateCustomersUpload(t *testing.T) {
	c := client()
	customers := make([]CorporateCustomer, 3)

	for i := range customers {
		customers[i] = CorporateCustomer{
			Nickname:   fmt.Sprintf("Name_%s", RandomString(8)),
			ExternalID: RandomString(8),
		}
	}

	defer gock.Off()

	str, _ := json.Marshal(customers)

	p := url.Values{
		"customersCorporate": {string(str)},
	}

	gock.New(crmURL).
		Post("/api/v5/customers-corporate/upload").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.CorporateCustomersUpload(customers)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CorporateCustomersUpload_Fail(t *testing.T) {
	c := client()

	customers := []CorporateCustomer{{ExternalID: strconv.Itoa(iCodeFail), ManagerID: 100001}}

	defer gock.Off()

	str, _ := json.Marshal(customers)
	p := url.Values{
		"customersCorporate": {string(str)},
	}

	gock.New(crmURL).
		Post("/api/v5/customers-corporate/upload").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(460).
		BodyString(fmt.Sprintf(`{
			"success": false,
			"uploadedCustomers": [],
			"failedCustomers": [{
				"externalId": "%d"
			}],
			"errorMsg": "Customers are loaded with errors",
			"errors": {
				"managerId": "Something went wrong"
			}
		}`, iCodeFail))

	data, status, err := c.CorporateCustomersUpload(customers)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}

	assert.Empty(t, data.UploadedCustomers)
	assert.Equal(t, HTTPStatusUnknown, status)
	assert.Equal(t, fmt.Sprintf("%d", iCodeFail), data.FailedCustomers[0].ExternalID)
	assert.Equal(t, "Customers are loaded with errors", err.Error())
	assert.Equal(t, "Something went wrong", err.(APIError).Errors()["managerId"]) //nolint:errorlint
}

func TestClient_CorporateCustomer(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/customers-corporate/ext-id").
		MatchParam("by", ByExternalID).
		MatchParam("site", "site").
		Reply(200).
		BodyString(`
		{
		  "success": true,
		  "customerCorporate": {
		    "type": "customer_corporate",
		    "id": 2346,
		    "externalId": "ext-id",
		    "nickName": "Test Customer 2",
		    "mainAddress": {
		      "id": 2034,
		      "externalId": "ext-addr-id223",
		      "name": "Main Address"
		    },
		    "createdAt": "2019-10-15 16:16:56",
		    "vip": false,
		    "bad": false,
		    "site": "site",
		    "marginSumm": 0,
		    "totalSumm": 0,
		    "averageSumm": 0,
		    "ordersCount": 0,
		    "costSumm": 0,
		    "customFields": {
			  "animal": "cat",
			  "animal_multiselect": ["cat", "dog"]
			},
		    "personalDiscount": 10,
		    "mainCompany": {
		      "id": 26,
		      "externalId": "company-ext-id",
		      "name": "name"
		    }
		  }
		}
		`)

	data, status, err := c.CorporateCustomer("ext-id", ByExternalID, "site")
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CorporateCustomerAddresses(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/customers-corporate/ext-id/addresses").
		MatchParams(map[string]string{
			"by":           ByExternalID,
			"filter[name]": "Main Address",
			"limit":        "20",
			"page":         "1",
			"site":         "site",
		}).
		Reply(200).
		BodyString(`
		{
		  "success": true,
		  "addresses": [
		    {
		      "id": 2034,
		      "index": "123456",
		      "countryIso": "RU",
		      "region": "Russia",
		      "city": "Moscow",
		      "cityType": "city",
		      "street": "Pushkinskaya",
		      "streetType": "street",
		      "text": "street Pushkinskaya",
		      "externalId": "ext-addr-id223",
		      "name": "Main Address"
		    }
		  ]
		}
		`)

	data, status, err := c.CorporateCustomerAddresses("ext-id", CorporateCustomerAddressesRequest{
		Filter: CorporateCustomerAddressesFilter{
			Name: "Main Address",
		},
		By:    ByExternalID,
		Site:  "site",
		Limit: 20,
		Page:  1,
	})

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if len(data.Addresses) == 0 {
		t.Error("data.Addresses must not be empty")
	}
}

func TestClient_CorporateCustomerAddressesCreate(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Post("/customers-corporate/ext-id/addresses/create").
		Reply(201).
		BodyString(`{"success":true,"id":1}`)

	data, status, err := c.CorporateCustomerAddressesCreate("ext-id", ByExternalID, CorporateCustomerAddress{
		Text: "this is new address",
		Name: "New Address",
	}, "site")

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CorporateCustomerAddressesEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Post("/customers-corporate/customer-ext-id/addresses/addr-ext-id/edit").
		Reply(200).
		BodyString(`{"success":true,"id":1}`)

	data, status, err := c.CorporateCustomerAddressesEdit(
		"customer-ext-id",
		ByExternalID,
		ByExternalID,
		CorporateCustomerAddress{
			ExternalID: "addr-ext-id",
			Name:       "Main Address 2",
		},
		"site",
	)

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CorporateCustomerCompanies(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/customers-corporate/ext-id/companies").
		MatchParams(map[string]string{
			"by":            ByExternalID,
			"filter[ids][]": "1",
			"limit":         "20",
			"page":          "1",
			"site":          "site",
		}).
		Reply(200).
		BodyString(`
		{
		  "success": true,
		  "companies": [
		    {
		      "isMain": true,
		      "id": 1,
		      "externalId": "company-ext-id",
		      "customer": {
		        "site": "site",
		        "id": 2346,
		        "externalId": "ext-id",
		        "type": "customer_corporate"
		      },
		      "active": true,
		      "name": "name",
		      "brand": "brand",
		      "site": "https://retailcrm.pro",
		      "createdAt": "2019-10-15 16:16:56",
		      "contragent": {
		        "contragentType": "legal-entity",
		        "legalName": "Legal Name",
		        "legalAddress": "Legal Address",
		        "INN": "000000000",
		        "OKPO": "000000000",
		        "KPP": "000000000",
		        "OGRN": "000000000",
		        "BIK": "000000000",
		        "bank": "bank",
		        "bankAddress": "bankAddress",
		        "corrAccount": "corrAccount",
		        "bankAccount": "bankAccount"
		      },
		      "address": {
		        "id": 2034,
		        "index": "123456",
		        "countryIso": "RU",
		        "region": "Russia",
		        "city": "Moscow",
		        "cityType": "city",
		        "street": "Pushkinskaya",
		        "streetType": "street",
		        "text": "street Pushkinskaya",
		        "externalId": "ext-addr-id",
		        "name": "Main Address 2"
		      },
		      "marginSumm": 0,
		      "totalSumm": 0,
		      "averageSumm": 0,
		      "ordersCount": 0,
		      "costSumm": 0,
		      "customFields": {
			    "field_multiselect": ["test1", "test2"],
				"field_select": "test3",
				"field_string": "test_string",
				"field_float": 4.56,
				"field_integer": 789
   			  }
		    }
		  ]
		}
		`)

	data, status, err := c.CorporateCustomerCompanies("ext-id", IdentifiersPairRequest{
		Filter: IdentifiersPairFilter{
			Ids: []string{"1"},
		},
		By:    ByExternalID,
		Site:  "site",
		Limit: 20,
		Page:  1,
	})

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if len(data.Companies) == 0 {
		t.Error("data.Companies must not be empty")
	}
}

func TestClient_CorporateCustomerCompaniesCreate(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Post("/customers-corporate/ext-id/companies/create").
		Reply(201).
		BodyString(`{"success":true,"id":1}`)

	data, status, err := c.CorporateCustomerCompaniesCreate("ext-id", ByExternalID, Company{
		Name: "New Company",
	}, "site")

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CorporateCustomerCompaniesEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Post("/customers-corporate/customer-ext-id/companies/company-ext-id/edit").
		Reply(200).
		BodyString(`{"success":true,"id":1}`)

	data, status, err := c.CorporateCustomerCompaniesEdit(
		"customer-ext-id",
		ByExternalID,
		ByExternalID,
		Company{
			ExternalID: "company-ext-id",
			Name:       "New Company Name 2",
		},
		"site",
	)

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CorporateCustomerContacts(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/customers-corporate/ext-id/contacts").
		MatchParams(map[string]string{
			"by":    ByExternalID,
			"limit": "20",
			"page":  "1",
			"site":  "site",
		}).
		Reply(200).
		BodyString(`
		{
		  "success": true,
		  "contacts": [
		    {
		      "isMain": false,
		      "customer": {
		        "id": 2347,
		        "site": "site"
		      },
		      "companies": []
		    }
		  ]
		}
		`)

	data, status, err := c.CorporateCustomerContacts("ext-id", IdentifiersPairRequest{
		Filter: IdentifiersPairFilter{},
		By:     ByExternalID,
		Site:   "site",
		Limit:  20,
		Page:   1,
	})

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if len(data.Contacts) == 0 {
		t.Error("data.Contacts must not be empty")
	}
}

func TestClient_CorporateCustomerContactsCreate(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Post("/customers/create").
		Reply(201).
		BodyString(`{"success":true,"id":2}`)

	gock.New(crmURL).
		Post("/customers-corporate/ext-id/contacts/create").
		Reply(201).
		BodyString(`{"success":true,"id":3}`)

	createResponse, createStatus, createErr := c.CustomerCreate(Customer{
		ExternalID: "test-customer-as-contact-person",
		FirstName:  "Contact",
		LastName:   "Person",
	}, "site")

	if createErr != nil {
		t.Errorf("%v", createErr)
	}

	if createStatus >= http.StatusBadRequest {
		t.Errorf("%v", createErr)
	}

	if createResponse.Success != true {
		t.Errorf("%v", createErr)
	}

	if createResponse.ID != 2 {
		t.Errorf("invalid createResponse.ID: should be `2`, got `%d`", createResponse.ID)
	}

	data, status, err := c.CorporateCustomerContactsCreate("ext-id", ByExternalID, CorporateCustomerContact{
		IsMain: false,
		Customer: CorporateCustomerContactCustomer{
			ExternalID: "test-customer-as-contact-person",
			Site:       "site",
		},
		Companies: []IdentifiersPair{},
	}, "site")

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if data.ID != 3 {
		t.Errorf("invalid data.ID: should be `3`, got `%d`", data.ID)
	}
}

func TestClient_CorporateCustomerContactsEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Post("/customers-corporate/ext-id/contacts/2350/edit").
		Reply(200).
		BodyString(`{"success":true,"id":19}`)

	data, status, err := c.CorporateCustomerContactsEdit("ext-id", ByExternalID, ByID, CorporateCustomerContact{
		IsMain: false,
		Customer: CorporateCustomerContactCustomer{
			ID: 2350,
		},
	}, "site")

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("(%d) %v", status, err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if data.ID == 0 {
		t.Errorf("invalid data.ID: should be `19`, got `%d`", data.ID)
	}
}

func TestClient_CorporateCustomerEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Post("/customers-corporate/ext-id/edit").
		Reply(200).
		BodyString(`{"success":true,"id":2346}`)

	data, status, err := c.CorporateCustomerEdit(CorporateCustomer{
		ExternalID: "ext-id",
		Nickname:   "Another Nickname 2",
		Vip:        true,
	}, ByExternalID, "site")

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("(%d) %v", status, err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_ClearCart(t *testing.T) {
	c := client()

	tm := "2025-04-14 15:50:00"
	clearedAt, err := time.Parse("2006-01-02 15:04:05", tm)
	require.NoError(t, err)

	site := "site_id"
	filter := SiteFilter{SiteBy: "id"}
	request := ClearCartRequest{
		ClearedAt: clearedAt.UTC().Format(constant.DateTimeWithZoneFormat),
		Customer: CartCustomer{
			ID:         1,
			ExternalID: "ext_id",
			Site:       "site",
			GaClientID: "ga_client_id",
		},
		Order: ClearCartOrder{
			ID:         1,
			ExternalID: "ext_id",
			Number:     "abc123",
		},
	}

	expectedJSON := `{
	"clearedAt": "2025-04-14 15:50:00+00:00",
	"customer": {
		"id": 1,
		"externalId": "ext_id",
		"site": "site",
		"gaClientId": "ga_client_id"
	},
	"order": {
		"id": 1,
		"externalId": "ext_id",
		"number": "abc123"
	}
}`

	defer gock.Off()
	gock.New(crmURL).
		Post(fmt.Sprintf("/customer-interaction/%s/cart/clear", site)).
		AddMatcher(func(request *http.Request, _ *gock.Request) (bool, error) {
			body, err := io.ReadAll(request.Body)
			require.NoError(t, err)
			request.Body = io.NopCloser(bytes.NewBuffer(body))

			val, err := url.ParseQuery(string(body))
			require.NoError(t, err)

			val.Get("cart")

			if !assert.JSONEq(t, expectedJSON, val.Get("cart")) {
				return false, errors.New("unequal values")
			}

			return true, nil
		}).
		MatchParam("siteBy", filter.SiteBy).
		Reply(200).
		BodyString(`{"success":true}`)

	data, status, err := c.ClearCart(site, filter, request)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("(%d) %v", status, err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_SetCart(t *testing.T) {
	c := client()

	site := "site_id"
	filter := SiteFilter{SiteBy: "id"}
	request := SetCartRequest{
		ExternalID: "ext_id",
		DroppedAt:  time.Now().UTC().Format(constant.DateTimeWithZoneFormat),
		Link:       "link",
		Customer: CartCustomer{
			ID:         1,
			ExternalID: "ext_id",
			Site:       "site",
			BrowserID:  "browser_id",
			GaClientID: "ga_client_id",
		},
		Items: []SetCartItem{
			{
				Quantity: 1,
				Price:    1.0,
				Offer: SetCartOffer{
					ID:         1,
					ExternalID: "ext_id",
					XMLID:      "xml_id",
				},
			},
		},
	}

	defer gock.Off()
	gock.New(crmURL).
		Post(fmt.Sprintf("/customer-interaction/%s/cart/set", site)).
		AddMatcher(func(req *http.Request, _ *gock.Request) (bool, error) {
			body, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			req.Body = io.NopCloser(bytes.NewBuffer(body))

			val, err := url.ParseQuery(string(body))
			require.NoError(t, err)

			cartJSON := val.Get("cart")
			var cart SetCartRequest
			require.NoError(t, json.Unmarshal([]byte(cartJSON), &cart))

			equal := assert.Equal(t, "ext_id", cart.ExternalID) &&
				assert.NotEmpty(t, cart.DroppedAt) &&
				assert.Equal(t, 1, cart.Customer.ID) &&
				assert.Equal(t, "ext_id", cart.Customer.ExternalID) &&
				assert.Equal(t, "site", cart.Customer.Site) &&
				assert.Equal(t, "ga_client_id", cart.Customer.GaClientID) &&
				assert.Equal(t, float64(1), cart.Items[0].Quantity) &&
				assert.Equal(t, float64(1), cart.Items[0].Price) &&
				assert.Equal(t, 1, cart.Items[0].Offer.ID) &&
				assert.Equal(t, "ext_id", cart.Items[0].Offer.ExternalID) &&
				assert.Equal(t, "xml_id", cart.Items[0].Offer.XMLID)

			if !equal {
				return false, errors.New("unequal values")
			}

			return true, nil
		}).
		MatchParam("siteBy", filter.SiteBy).
		Reply(200).
		BodyString(`{"success":true}`)

	data, status, err := c.SetCart(site, filter, request)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("(%d) %v", status, err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_GetCart(t *testing.T) {
	c := client()

	site := "site_id"
	customer := "customer_id"
	filter := GetCartFilter{
		SiteBy: "code",
		By:     "externalId",
	}

	expCart := Cart{
		Currency:   "currency",
		ExternalID: "ext_id",
		DroppedAt:  "2025-04-14 14:32:14+03:00",
		ClearedAt:  "2025-04-14 14:52:14+03:00",
		Link:       "link",
		Items: []CartItem{
			{
				ID:       1,
				Quantity: 2,
				Price:    3.0,
				Offer: CartOffer{
					DisplayName: "name",
					ID:          1,
					ExternalID:  "ext_id",
					XMLID:       "xml_id",
					Name:        "name",
					Article:     "article",
					VatRate:     "vat_rate",
					Properties: StringMap{
						"a": "b",
						"c": "d",
					},
					Barcode: "barcode",
				},
			},
		},
	}

	cartResp := CartResponse{
		SuccessfulResponse: SuccessfulResponse{Success: true},
		Cart:               expCart,
	}

	defer gock.Off()
	gock.New(crmURL).
		Get(fmt.Sprintf("/customer-interaction/%s/cart/%s", site, customer)).
		MatchParams(map[string]string{
			"siteBy": filter.SiteBy,
			"by":     filter.By,
		}).
		Reply(200).
		JSON(cartResp)

	data, status, err := c.GetCart(site, customer, filter)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("(%d) %v", status, err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if !reflect.DeepEqual(expCart, data.Cart) {
		t.Errorf("%v", err)
	}

}

func TestClient_GetFavorites(t *testing.T) {
	c := client()

	site := "site_id"
	customer := "customer_id"
	filter := FavoritesFilter{
		SiteBy: "code",
		By:     "externalId",
	}

	favoritesResp := FavoritesResponse{
		SuccessfulResponse: SuccessfulResponse{Success: true},
		Favorites: []FavoriteCustomerOffer{
			{
				Offer: Offer{
					ID:         1,
					ExternalID: "ext_id_1",
					XMLID:      "xml_id_1",
				},
				CreatedAt: "2025-04-14 14:32:14+03:00",
			},
			{
				Offer: Offer{
					ID:         2,
					ExternalID: "ext_id_2",
					XMLID:      "xml_id_2",
				},
				CreatedAt: "2025-04-14 15:32:14+03:00",
			},
		},
	}

	defer gock.Off()
	gock.New(crmURL).
		Get(fmt.Sprintf("/customer-interaction/%s/favorites/%s", site, customer)).
		MatchParams(map[string]string{
			"siteBy": filter.SiteBy,
			"by":     filter.By,
		}).
		Reply(http.StatusOK).
		JSON(map[string]interface{}{"success": true, "favorites": favoritesResp.Favorites})

	data, status, err := c.GetFavorites(site, customer, filter)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("(%d) %v", status, err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if !reflect.DeepEqual(favoritesResp.Favorites, data.Favorites) {
		t.Errorf("unexpected favorites: got %#v, want %#v", data.Favorites, favoritesResp.Favorites)
	}
}

func TestClient_AddFavorite(t *testing.T) {
	c := client()

	site := "site_id"
	customer := "customer_id"
	filter := FavoritesFilter{SiteBy: "id"}
	request := ChangeFavoritesRequest{
		Offer: SerializedRelationOffer{
			ID:         1,
			ExternalID: "ext_id",
			XMLID:      "xml_id",
		},
	}

	defer gock.Off()
	gock.New(crmURL).
		Post(fmt.Sprintf("/customer-interaction/%s/favorites/%s/add", site, customer)).
		AddMatcher(func(req *http.Request, _ *gock.Request) (bool, error) {
			body, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			req.Body = io.NopCloser(bytes.NewBuffer(body))

			val, err := url.ParseQuery(string(body))
			require.NoError(t, err)

			data := val.Get("favorite")
			var incoming ChangeFavoritesRequest
			require.NoError(t, json.Unmarshal([]byte(data), &incoming))

			equal := assert.Equal(t, 1, incoming.Offer.ID) &&
				assert.Equal(t, "ext_id", incoming.Offer.ExternalID) &&
				assert.Equal(t, "xml_id", incoming.Offer.XMLID)

			if !equal {
				return false, errors.New("unequal values")
			}

			return true, nil
		}).
		MatchParam("siteBy", filter.SiteBy).
		Reply(http.StatusOK).
		BodyString(`{"success":true}`)

	data, status, err := c.AddFavorite(site, customer, filter, request)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("(%d) %v", status, err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_RemoveFavorite(t *testing.T) {
	c := client()

	site := "site_id"
	customer := "customer_id"
	filter := FavoritesFilter{SiteBy: "id"}
	request := ChangeFavoritesRequest{
		Offer: SerializedRelationOffer{
			ID:         1,
			ExternalID: "ext_id",
			XMLID:      "xml_id",
		},
	}

	defer gock.Off()
	gock.New(crmURL).
		Post(fmt.Sprintf("/customer-interaction/%s/favorites/%s/remove", site, customer)).
		AddMatcher(func(req *http.Request, _ *gock.Request) (bool, error) {
			body, err := io.ReadAll(req.Body)
			require.NoError(t, err)
			req.Body = io.NopCloser(bytes.NewBuffer(body))

			val, err := url.ParseQuery(string(body))
			require.NoError(t, err)

			data := val.Get("favorite")
			var incoming ChangeFavoritesRequest
			require.NoError(t, json.Unmarshal([]byte(data), &incoming))

			equal := assert.Equal(t, 1, incoming.Offer.ID) &&
				assert.Equal(t, "ext_id", incoming.Offer.ExternalID) &&
				assert.Equal(t, "xml_id", incoming.Offer.XMLID)

			if !equal {
				return false, errors.New("unequal values")
			}

			return true, nil
		}).
		MatchParam("siteBy", filter.SiteBy).
		Reply(http.StatusOK).
		BodyString(`{"success":true}`)

	data, status, err := c.RemoveFavorite(site, customer, filter, request)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("(%d) %v", status, err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_NotesNotes(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/customers/notes").
		MatchParam("page", "1").
		Reply(200).
		BodyString(`{"success": true, "notes": [{"id": 1}]}`)

	data, status, err := c.CustomerNotes(NotesRequest{Page: 1})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if len(data.Notes) == 0 {
		t.Errorf("%v", err)
	}
}

func TestClient_NotesNotes_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/customers/notes").
		MatchParam("filter[createdAtFrom]", "2020-13-12").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters", "ErrorsList": {"children[createdAtFrom]": "This value is not valid."}}`)

	data, _, err := c.CustomerNotes(NotesRequest{
		Filter: NotesFilter{CreatedAtFrom: "2020-13-12"},
	})
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_NotesCreateDelete(t *testing.T) {
	c := client()

	note := Note{
		Text:      "some text",
		ManagerID: user,
		Customer: &Customer{
			ID: 123,
		},
	}

	defer gock.Off()

	jr, _ := json.Marshal(&note)

	p := url.Values{
		"note": {string(jr)},
	}

	gock.New(crmURL).
		Post("/customers/notes/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true, "id": 1}`)

	noteCreateResponse, noteCreateStatus, err := c.CustomerNoteCreate(note)
	if err != nil {
		t.Errorf("%v", err)
	}

	if noteCreateStatus != http.StatusCreated {
		t.Errorf("%v", err)
	}

	if noteCreateResponse.Success != true {
		t.Errorf("%v", err)
	}

	p = url.Values{
		"id": {"1"},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/api/v5/customers/notes/%d/delete", 1)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	noteDeleteResponse, noteDeleteStatus, err := c.CustomerNoteDelete(noteCreateResponse.ID)
	if err != nil {
		t.Errorf("%v", err)
	}

	if noteDeleteStatus != http.StatusOK {
		t.Errorf("%v", err)
	}

	if noteDeleteResponse.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_NotesCreateDelete_Fail(t *testing.T) {
	c := client()
	defer gock.Off()

	note := Note{
		Text:      "some text",
		ManagerID: user,
		Customer:  &Customer{},
	}

	jr, _ := json.Marshal(&note)

	p := url.Values{
		"note": {string(jr)},
	}

	gock.New(crmURL).
		Post("/customers/notes/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the entity format", "ErrorsList": {"customer": "Set one of the following fields: id, externalId"}}`)

	data, _, err := c.CustomerNoteCreate(note)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}

	p = url.Values{
		"id": {strconv.Itoa(iCodeFail)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/customers/notes/%d/delete", iCodeFail)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Note not found map"}`)

	noteDeleteResponse, noteDeleteStatus, err := c.CustomerNoteDelete(iCodeFail)
	if err == nil {
		t.Error("Error must be return")
	}

	if noteDeleteStatus < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if noteDeleteResponse.Success != false {
		t.Error(successFail)
	}
}

func TestClient_OrdersOrders(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/orders").
		MatchParam("filter[city]", "Москва").
		MatchParam("page", "1").
		Reply(200).
		BodyString(`{"success": true, "orders":  [{"id": 1}]}`)

	data, status, err := c.Orders(OrdersRequest{Filter: OrdersFilter{City: "Москва"}, Page: 1})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_OrdersActualDTOFields(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/orders").
		MatchParam("filter[segment]", "vip").
		MatchParam("filter[customerType]", "customer").
		MatchParam("filter[productSearchType]", "name").
		MatchParam("filter[statusHistorySequence][]", "new").
		MatchParam("filter[deliveryStates][]", "processing").
		MatchParam("filter[deliveryExternalId]", "delivery-1").
		MatchParam("filter[companyName]", "RetailCRM").
		MatchParam("filter[deliveryAddressNotes]", "front door").
		MatchParam("filter[productGroups][]", "12").
		MatchParam("filter[receiptOrderStatus]", "done").
		MatchParam("filter[mgChannels][]", "7").
		MatchParam("filter[tasksCounts]", "2").
		MatchParam("filter[tags][]", "priority").
		MatchParam("filter[attachedTags][]", "new-client").
		Reply(http.StatusOK).
		BodyString(`{
			"success": true,
			"orders": [{
				"id": 1,
				"company": {
					"averageSumm": 1000,
					"avgMarginSumm": 200,
					"costSumm": 300,
					"marginSumm": 400,
					"ordersCount": 5,
					"totalSumm": 6000
				},
				"items": [{
					"offer": {
						"displayName": "SKU display name"
					}
				}],
				"links": [{
					"order": {
						"id": 2,
						"number": "1002",
						"externalId": "external-2"
					}
				}]
			}]
		}`)

	data, status, err := c.Orders(OrdersRequest{
		Filter: OrdersFilter{
			Segment:               "vip",
			CustomerType:          "customer",
			ProductSearchType:     "name",
			StatusHistorySequence: []string{"new"},
			DeliveryStates:        []string{"processing"},
			DeliveryExternalID:    "delivery-1",
			CompanyName:           "RetailCRM",
			DeliveryAddressNotes:  "front door",
			ProductGroups:         []int{12},
			ReceiptOrderStatus:    "done",
			MGChannels:            []int{7},
			TasksCounts:           2,
			Tags:                  []string{"priority"},
			AttachedTags:          []string{"new-client"},
		},
	})

	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.True(t, data.Success)
	assert.Len(t, data.Orders, 1)
	assert.Equal(t, float32(1000), data.Orders[0].Company.AverageSumm)
	assert.Equal(t, float32(200), data.Orders[0].Company.AvgMarginSumm)
	assert.Equal(t, float32(300), data.Orders[0].Company.CostSumm)
	assert.Equal(t, float32(400), data.Orders[0].Company.MarginSumm)
	assert.Equal(t, 5, data.Orders[0].Company.OrdersCount)
	assert.Equal(t, float32(6000), data.Orders[0].Company.TotalSumm)
	assert.Equal(t, "SKU display name", data.Orders[0].Items[0].Offer.DisplayName)
	assert.Equal(t, "external-2", data.Orders[0].Links[0].Order.ExternalID)
}

func TestClient_OrdersOrders_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/orders").
		MatchParam("filter[attachments]", "7").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters", "ErrorsList": {"children[attachments]": "SThis value is not valid."}}`)

	data, _, err := c.Orders(OrdersRequest{Filter: OrdersFilter{Attachments: 7}})
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_LinksCreate(t *testing.T) {
	c := client()

	orders := []LinkedOrder{{ID: 10}, {ID: 12}}

	link := SerializedOrderLink{
		Comment: "comment",
		Orders:  orders,
	}

	linkJSON, _ := json.Marshal(link)

	p := url.Values{
		"link": {string(linkJSON)},
	}

	defer gock.Off()

	gock.New(crmURL).
		Post("/links/create").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, status, err := c.LinksCreate(link)

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_LinksCreate_Fail(t *testing.T) {
	c := client()

	orders := []LinkedOrder{{ID: 10}}

	link := SerializedOrderLink{
		Comment: "comment",
		Orders:  orders,
	}

	linkJSON, _ := json.Marshal(link)

	p := url.Values{
		"link": {string(linkJSON)},
	}

	defer gock.Off()

	gock.New(crmURL).
		Post("/links/create").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"errorMsg": "Errors in the entity format", errors: [orders: "This collection should contain 2 elements or more."}`)

	data, _, err := c.LinksCreate(link)

	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_ClientIdsUpload(t *testing.T) {
	c := client()

	clientIds := []ClientID{
		{
			Value:    "value",
			Order:    LinkedOrder{ID: 10, ExternalID: "externalID", Number: "number"},
			Customer: SerializedEntityCustomer{ID: 10, ExternalID: "externalID"},
			Site:     "site",
		},
		{
			Value:    "value2",
			Order:    LinkedOrder{ID: 12, ExternalID: "externalID2", Number: "number2"},
			Customer: SerializedEntityCustomer{ID: 12, ExternalID: "externalID2"},
			Site:     "site2",
		},
	}

	clientIdsJSON, _ := json.Marshal(&clientIds)

	p := url.Values{
		"clientIds": {string(clientIdsJSON)},
	}

	defer gock.Off()
	gock.New(crmURL).
		Post("/web-analytics/client-ids/upload").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, status, err := c.ClientIdsUpload(clientIds)

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_ClientIdsUpload_Fail(t *testing.T) {
	c := client()

	clientIds := []ClientID{
		{
			Value:    "value",
			Order:    LinkedOrder{ID: 10},
			Customer: SerializedEntityCustomer{},
		},
	}

	clientIdsJSON, _ := json.Marshal(&clientIds)

	p := url.Values{
		"clientIds": {string(clientIdsJSON)},
	}

	defer gock.Off()
	gock.New(crmURL).
		Post("/web-analytics/client-ids/upload").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`
			{
				"errorMsg": "ClientIds are loaded with errors",
				"errors": [0: "customer: Set one of the following fields: id, externalId"]
			}
		`)

	data, _, err := c.ClientIdsUpload(clientIds)

	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_SourcesUpload(t *testing.T) {
	c := client()

	sources := []Source{
		{
			Source:   "source",
			Medium:   "medium",
			Campaign: "campaign",
			Keyword:  "keyword",
			Content:  "content",
			ClientID: "10",
			Order:    &LinkedOrder{ID: 10, ExternalID: "externalId", Number: "number"},
			Customer: &SerializedEntityCustomer{ID: 10, ExternalID: "externalId"},
			Site:     "site",
		},
	}

	sourcesJSON, _ := json.Marshal(&sources)

	p := url.Values{
		"sources": {string(sourcesJSON)},
	}

	defer gock.Off()
	gock.New(crmURL).
		Post("/web-analytics/sources/upload").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, status, err := c.SourcesUpload(sources)

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_SourcesUpload_Fail(t *testing.T) {
	c := client()

	sources := []Source{
		{
			Source:   "source",
			Medium:   "medium",
			Campaign: "campaign",
			Keyword:  "keyword",
			Content:  "content",
			ClientID: "12",
			Order:    &LinkedOrder{ID: 10, ExternalID: "externalId", Number: "number"},
			Customer: &SerializedEntityCustomer{},
			Site:     "site",
		},
	}

	sourcesJSON, _ := json.Marshal(&sources)

	p := url.Values{
		"sources": {string(sourcesJSON)},
	}

	gock.New(crmURL).
		Post("/web-analytics/sources/upload").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`
			{
				"errorMsg": "ClientIds are loaded with errors",
				"errors": [0: "customer: Set one of the following fields: id, externalId"]
			}
		`)

	data, _, err := c.SourcesUpload(sources)

	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_Currencies(t *testing.T) {
	c := client()

	defer gock.Off()
	gock.New(crmURL).
		Get("/reference/currencies").
		Reply(200).
		BodyString(`
			{
				"success": true,
				"currencies": [
					{
						"id": 10,
						"code": "code",
						"isBase": true,
						"isAutoConvert": true,
						"autoConvertExtraPercent": 1,
						"manualConvertNominal": 1,
						"manualConvertValue": 1.5
					},
					{		
						"id": 12,
						"code": "code2",
						"isBase": false,
						"isAutoConvert": false,
						"autoConvertExtra_percent": 2,
						"manualConvertNominal": 5,
						"manualConvertValue": 60.25
					}
				]
			}`)

	resp := CurrencyResponse{
		Success: true,
		Currencies: []Currency{
			{
				ID:                      10,
				Code:                    "code",
				IsBase:                  true,
				IsAutoConvert:           true,
				AutoConvertExtraPercent: 1,
				ManualConvertNominal:    1,
				ManualConvertValue:      1.5,
			},
			{
				ID:                      12,
				Code:                    "code2",
				IsBase:                  false,
				IsAutoConvert:           false,
				AutoConvertExtraPercent: 0,
				ManualConvertNominal:    5,
				ManualConvertValue:      60.25,
			},
		},
	}

	data, status, err := c.Currencies()

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}

	assert.Equal(t, resp, data)
}

func TestClient_CurrenciesCreate(t *testing.T) {
	c := client()

	currency := Currency{
		ID:                      10,
		Code:                    "RUB",
		IsBase:                  true,
		IsAutoConvert:           true,
		AutoConvertExtraPercent: 1,
		ManualConvertNominal:    1,
		ManualConvertValue:      1.5,
	}

	currencyJSON, _ := json.Marshal(&currency)

	p := url.Values{
		"currency": {string(currencyJSON)},
	}

	defer gock.Off()
	gock.New(crmURL).
		Post("/reference/currencies/create").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true, "id": 10}`)

	data, status, err := c.CurrenciesCreate(currency)

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}

	assert.Equal(t, currency.ID, data.ID)
}

func TestClient_CurrenciesEdit(t *testing.T) {
	c := client()

	currency := Currency{
		ID:                      10,
		Code:                    "code",
		IsBase:                  true,
		IsAutoConvert:           true,
		AutoConvertExtraPercent: 1,
		ManualConvertNominal:    1,
		ManualConvertValue:      1.5,
	}
	var uid = strconv.Itoa(currency.ID)
	currencyJSON, _ := json.Marshal(&currency)

	p := url.Values{
		"currency": {string(currencyJSON)},
	}

	defer gock.Off()
	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/currencies/%s/edit", uid)).
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.CurrenciesEdit(currency)

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_OrderChange(t *testing.T) {
	c := client()

	random := RandomString(8)

	f := Order{
		FirstName:  "Понтелей",
		LastName:   "Турбин",
		Patronymic: "Аристархович",
		ExternalID: random,
		Email:      fmt.Sprintf("%s@example.com", random),
		Contact: &Customer{
			ID:        4512,
			BrowserID: "collector-browser-id",
			Site:      "site",
		},
	}

	defer gock.Off()

	jr, _ := json.Marshal(&f)

	p := url.Values{
		"order": {string(jr)},
	}

	gock.New(crmURL).
		Post("/orders/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{
    "success": true,
    "id": 1,
    "order": {
        "slug": 1,
        "id": 1,
        "number": "1A",
        "orderMethod": "shopping-cart",
        "countryIso": "RU",
        "createdAt": "2020-07-14 11:44:43",
        "statusUpdatedAt": "2020-07-14 11:44:43",
        "summ": 0,
        "totalSumm": 0,
        "prepaySum": 0,
        "purchaseSumm": 0,
        "markDatetime": "2020-07-14 11:44:43",
        "call": false,
        "expired": false,
        "customer": {
            "type": "customer",
            "id": 1,
            "isContact": false,
            "createdAt": "2020-07-14 11:44:43",
            "vip": false,
            "bad": false,
            "site": "site",
            "contragent": {
                "contragentType": "individual"
            },
            "tags": [],
            "marginSumm": 0,
            "totalSumm": 0,
            "averageSumm": 0,
            "ordersCount": 0,
            "personalDiscount": 0,
            "segments": [],
            "email": "",
            "phones": []
        },
        "contact": {
            "type": "customer",
            "id": 4512,
            "isContact": false,
            "createdAt": "2020-07-14 11:44:43",
            "vip": false,
            "bad": false,
            "site": "site",
            "contragent": {
                "contragentType": "individual"
            },
            "tags": [],
            "marginSumm": 0,
            "totalSumm": 0,
            "averageSumm": 0,
            "ordersCount": 0,
            "personalDiscount": 0,
            "segments": [],
            "email": "",
            "phones": []
        },
        "contragent": {
            "contragentType": "individual"
        },
        "delivery": {
            "cost": 0,
            "netCost": 0,
            "address": {}
        },
        "site": "site",
        "status": "new",
        "items": [],
        "payments": [],
        "fromApi": true,
        "shipmentStore": "main",
        "shipped": false
    }
}`)

	cr, sc, err := c.OrderCreate(f)
	if err != nil {
		t.Errorf("%v", err)
	}

	if sc != http.StatusCreated {
		t.Errorf("%v", err)
	}

	if cr.Success != true {
		t.Errorf("%v", err)
	}

	if cr.Order.Number != "1A" {
		t.Errorf("invalid order number: got %s want %s", cr.Order.Number, "1A")
	}

	if cr.Order.Contact == nil || cr.Order.Contact.ID != 4512 {
		t.Errorf("unexpected contact: %#v", cr.Order.Contact)
	}

	f.ID = cr.ID
	f.CustomerComment = "test comment"

	jr, _ = json.Marshal(&f)

	p = url.Values{
		"by":    {string(ByID)},
		"order": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/orders/%d/edit", f.ID)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	ed, se, err := c.OrderEdit(f, ByID)
	if err != nil {
		t.Errorf("%v", err)
	}

	if se != http.StatusOK {
		t.Errorf("%v", err)
	}

	if ed.Success != true {
		t.Errorf("%v", err)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/orders/%s", f.ExternalID)).
		MatchParam("by", ByExternalID).
		Reply(200).
		BodyString(`{
			"success": true,
			"order": {
				"id": 1,
				"company": {
					"averageSumm": 1000,
					"ordersCount": 5
				},
				"items": [{
					"offer": {
						"displayName": "SKU display name"
					}
				}],
				"links": [{
					"order": {
						"externalId": "external-2"
					}
				}]
			}
		}`)

	data, status, err := c.Order(f.ExternalID, ByExternalID, "")
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	assert.Equal(t, float32(1000), data.Order.Company.AverageSumm)
	assert.Equal(t, 5, data.Order.Company.OrdersCount)
	assert.Equal(t, "SKU display name", data.Order.Items[0].Offer.DisplayName)
	assert.Equal(t, "external-2", data.Order.Links[0].Order.ExternalID)
}

func TestClient_OrderChange_Fail(t *testing.T) {
	c := client()

	random := RandomString(8)

	f := Order{
		FirstName:       "Понтелей",
		LastName:        "Турбин",
		Patronymic:      "Аристархович",
		ExternalID:      random,
		Email:           fmt.Sprintf("%s@example.com", random),
		CustomerComment: "test comment",
	}

	defer gock.Off()

	jr, _ := json.Marshal(&f)

	p := url.Values{
		"by":    {string(ByID)},
		"order": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/orders/%d/edit", f.ID)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Not found map"}`)

	data, _, err := c.OrderEdit(f, ByID)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_OrdersUpload(t *testing.T) {
	c := client()
	orders := make([]Order, 3)

	for i := range orders {
		orders[i] = Order{
			FirstName:  fmt.Sprintf("Name_%s", RandomString(8)),
			LastName:   fmt.Sprintf("Test_%s", RandomString(8)),
			ExternalID: RandomString(8),
			Email:      fmt.Sprintf("%s@example.com", RandomString(8)),
		}
	}

	defer gock.Off()

	jr, _ := json.Marshal(&orders)

	p := url.Values{
		"orders": {string(jr)},
	}

	gock.New(crmURL).
		Post("/orders/upload").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.OrdersUpload(orders)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_OrdersUpload_Fail(t *testing.T) {
	c := client()

	orders := []Order{
		{
			FirstName:  fmt.Sprintf("Name_%s", RandomString(8)),
			LastName:   fmt.Sprintf("Test_%s", RandomString(8)),
			ExternalID: strconv.Itoa(iCodeFail),
			Email:      fmt.Sprintf("%s@example.com", RandomString(8)),
			Items: []OrderItem{
				{Offer: Offer{ID: iCodeFail}},
			},
		},
	}

	defer gock.Off()

	jr, _ := json.Marshal(&orders)

	p := url.Values{
		"orders": {string(jr)},
	}

	gock.New(crmURL).
		Post("/orders/upload").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(460).
		BodyString(fmt.Sprintf(`{
			"success": false,
			"uploadedOrders": [],
			"failedOrders": [
				{
					"externalId": "%d"
				}
			],
			"errorMsg": "Orders are loaded with errors",
			"errors": [
				"items[0].offer.id: Offer with id %d not found."
			]
		}`, iCodeFail, iCodeFail))

	data, status, err := c.OrdersUpload(orders)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}

	assert.Equal(t, HTTPStatusUnknown, status)
	assert.Equal(t, fmt.Sprintf("%d", iCodeFail), data.FailedOrders[0].ExternalID)
	assert.Equal(t, "Orders are loaded with errors", err.Error())
	assert.Equal(t, "items[0].offer.id: Offer with id 123123 not found.", err.(APIError).Errors()["0"]) //nolint:errorlint
}

func TestClient_OrdersCombine(t *testing.T) {
	c := client()

	defer gock.Off()

	jr1, _ := json.Marshal(&Order{ID: 1})
	jr2, _ := json.Marshal(&Order{ID: 2})
	p := url.Values{
		"technique":   {"ours"},
		"order":       {string(jr1)},
		"resultOrder": {string(jr2)},
	}

	gock.New(crmURL).
		Post("/orders/combine").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.OrdersCombine("ours", Order{ID: 1}, Order{ID: 2})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_OrdersCombine_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	jr, _ := json.Marshal(&Order{})
	p := url.Values{
		"technique":   {"ours"},
		"order":       {string(jr)},
		"resultOrder": {string(jr)},
	}

	gock.New(crmURL).
		Post("/orders/combine").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Invalid input parameters"}`)

	data, _, err := c.OrdersCombine("ours", Order{}, Order{})
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_OrdersFixExternalIds(t *testing.T) {
	c := client()

	orders := []IdentifiersPair{{
		ID:         123,
		ExternalID: RandomString(8),
	}}

	defer gock.Off()

	jr, _ := json.Marshal(orders)
	p := url.Values{
		"orders": {string(jr)},
	}

	gock.New(crmURL).
		Post("/orders/fix-external-ids").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	fx, fe, err := c.OrdersFixExternalIds(orders)
	if err != nil {
		t.Errorf("%v", err)
	}

	if fe != http.StatusOK {
		t.Errorf("%v", err)
	}

	if fx.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_OrdersFixExternalIds_Fail(t *testing.T) {
	c := client()
	orders := []IdentifiersPair{{ExternalID: RandomString(8)}}

	defer gock.Off()

	jr, _ := json.Marshal(orders)
	p := url.Values{
		"orders": {string(jr)},
	}

	gock.New(crmURL).
		Post("/orders/fix-external-ids").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Invalid input parameters"}`)

	data, _, err := c.OrdersFixExternalIds(orders)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_OrdersStatuses(t *testing.T) {
	c := client()
	defer gock.Off()

	gock.New(crmURL).
		Get("/orders/statuses").
		MatchParam("ids[]", "1").
		MatchParam("externalIds[]", "2").
		Reply(200).
		BodyString(`
			{
				"success": true,
				"orders": [
					{
						"id": 1,
						"externalId": "123",
						"status": "New",
						"group": "new"
					},
					{
						"id": 123,
						"externalId": "2",
						"status": "New",
						"group": "new"
					}
				]
			}`)

	data, status, err := c.OrdersStatuses(OrdersStatusesRequest{
		IDs:         []int{1},
		ExternalIDs: []string{"2"},
	})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if len(data.Orders) == 0 {
		t.Errorf("%v", err)
	}
}

func TestClient_OrdersHistory(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/orders/history").
		MatchParam("filter[sinceId]", "20").
		Reply(200).
		BodyString(`{"success": true, "history": [{"id": 1}]}`)

	data, status, err := c.OrdersHistory(OrdersHistoryRequest{Filter: OrdersHistoryFilter{SinceID: 20}})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if len(data.History) == 0 {

		t.Errorf("%v", err)
	}
}

func TestClient_OrdersHistory_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/orders/history").
		MatchParam("filter[startDate]", "2020-13-12").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters", "ErrorsList": {"children[startDate]": "Значение недопустимо."}}`)

	data, _, err := c.OrdersHistory(OrdersHistoryRequest{Filter: OrdersHistoryFilter{StartDate: "2020-13-12"}})
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_PaymentCreateEditDelete(t *testing.T) {
	c := client()

	f := Payment{
		Order: &Order{
			ID: 123,
		},
		Amount: 300,
		Type:   "cash",
	}

	defer gock.Off()

	jr, _ := json.Marshal(f)
	p := url.Values{
		"payment": {string(jr)},
	}

	gock.New(crmURL).
		Post("/orders/payments/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true, "id": 1}`)

	paymentCreateResponse, status, err := c.OrderPaymentCreate(f)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusCreated {
		t.Errorf("%v", err)
	}

	if paymentCreateResponse.Success != true {
		t.Errorf("%v", err)
	}

	k := Payment{
		ID:     paymentCreateResponse.ID,
		Amount: 500,
	}

	jr, _ = json.Marshal(k)
	p = url.Values{
		"payment": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/orders/payments/%d/edit", paymentCreateResponse.ID)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	paymentEditResponse, status, err := c.OrderPaymentEdit(k, ByID)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if paymentEditResponse.Success != true {
		t.Errorf("%v", err)
	}

	p = url.Values{
		"id": {strconv.Itoa(paymentCreateResponse.ID)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/orders/payments/%d/delete", paymentCreateResponse.ID)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	paymentDeleteResponse, status, err := c.OrderPaymentDelete(paymentCreateResponse.ID)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if paymentDeleteResponse.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_PaymentInvoiceMethods(t *testing.T) {
	c := client()

	defer gock.Off()

	check := PaymentCheckRequest{
		InvoiceUUID: "invoice-uuid",
		Amount:      1000,
		Currency:    "RUB",
	}
	checkJSON, _ := json.Marshal(check)
	gock.New(crmURL).
		Post("/payment/check").
		MatchType("url").
		BodyString(url.Values{"check": {string(checkJSON)}}.Encode()).
		Reply(http.StatusOK).
		BodyString(`{"success": true, "result": {"success": true}}`)

	checkResponse, status, err := c.PaymentCheck(check)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.True(t, checkResponse.Success)
	assert.True(t, checkResponse.Result.Success)

	createInvoice := PaymentCreateInvoiceRequest{
		PaymentID: 12,
		ReturnURL: "https://example.com/return",
	}
	createInvoiceJSON, _ := json.Marshal(createInvoice)
	gock.New(crmURL).
		Post("/payment/create-invoice").
		MatchType("url").
		BodyString(url.Values{"createInvoice": {string(createInvoiceJSON)}}.Encode()).
		Reply(http.StatusOK).
		BodyString(`{"success": true, "result": {"link": "https://pay.example/invoice"}}`)

	createInvoiceResponse, status, err := c.PaymentCreateInvoice(createInvoice)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.True(t, createInvoiceResponse.Success)
	assert.Equal(t, "https://pay.example/invoice", createInvoiceResponse.Result.Link)

	invoiceImport := PaymentInvoiceImportRequest{
		PaymentID:  12,
		ExternalID: "invoice-1",
		Amount:     1000,
		Currency:   "RUB",
		Status:     "succeeded",
	}
	invoiceImportJSON, _ := json.Marshal(invoiceImport)
	gock.New(crmURL).
		Post("/payment/invoice/import").
		MatchType("url").
		BodyString(url.Values{"invoice": {string(invoiceImportJSON)}}.Encode()).
		Reply(http.StatusCreated).
		BodyString(`{"success": true, "invoice": {"invoiceUuid": "invoice-uuid", "status": "succeeded"}}`)

	invoiceResponse, status, err := c.PaymentInvoiceImport(invoiceImport)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusCreated, status)
	assert.True(t, invoiceResponse.Success)
	assert.Equal(t, "invoice-uuid", invoiceResponse.Invoice.InvoiceUUID)

	gock.New(crmURL).
		Get("/payment/invoice/invoice-uuid").
		Reply(http.StatusOK).
		BodyString(`{"success": true, "invoice": {"invoiceUuid": "invoice-uuid", "paymentId": 12}}`)

	invoiceResponse, status, err = c.PaymentInvoice("invoice-uuid")
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.True(t, invoiceResponse.Success)
	assert.Equal(t, 12, invoiceResponse.Invoice.PaymentID)

	updateInvoice := PaymentUpdateInvoiceRequest{
		InvoiceUUID: "invoice-uuid",
		Amount:      1200,
		Status:      "succeeded",
	}
	updateInvoiceJSON, _ := json.Marshal(updateInvoice)
	gock.New(crmURL).
		Post("/payment/update-invoice").
		MatchType("url").
		BodyString(url.Values{"updateInvoice": {string(updateInvoiceJSON)}}.Encode()).
		Reply(http.StatusOK).
		BodyString(`{"success": true}`)

	updateResponse, status, err := c.PaymentUpdateInvoice(updateInvoice)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.True(t, updateResponse.Success)
}

func TestClient_PaymentCreateEditDelete_Fail(t *testing.T) {
	c := client()

	f := Payment{
		Order:  &Order{},
		Amount: 300,
		Type:   "cash",
	}

	defer gock.Off()

	jr, _ := json.Marshal(f)
	p := url.Values{
		"payment": {string(jr)},
	}

	gock.New(crmURL).
		Post("/orders/payments/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the entity format", "ErrorsList": {"order": "Set one of the following fields: id, externalId, number"}}`)

	data, _, err := c.OrderPaymentCreate(f)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}

	k := Payment{
		ID:     iCodeFail,
		Amount: 500,
	}

	jr, _ = json.Marshal(k)
	p = url.Values{
		"payment": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/orders/payments/%d/edit", iCodeFail)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Payment not found"}`)

	paymentEditResponse, status, err := c.OrderPaymentEdit(k, ByID)
	if err == nil {
		t.Error("Error must be return")
	}

	if status < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if paymentEditResponse.Success != false {
		t.Error(successFail)
	}

	p = url.Values{
		"id": {strconv.Itoa(iCodeFail)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/orders/payments/%d/delete", iCodeFail)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Payment not found"}`)

	paymentDeleteResponse, status, err := c.OrderPaymentDelete(iCodeFail)
	if err == nil {
		t.Error("Error must be return")
	}

	if paymentDeleteResponse.Success != false {
		t.Error(successFail)
	}
}

func TestClient_TasksTasks(t *testing.T) {
	c := client()

	f := TasksRequest{
		Filter: TasksFilter{
			Creators: []int{123},
		},
		Page: 1,
	}
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/v5/tasks").
		MatchParam("filter[creators][]", "123").
		MatchParam("page", "1").
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.Tasks(f)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_TasksTasks_Fail(t *testing.T) {
	c := client()

	f := TasksRequest{
		Filter: TasksFilter{
			Creators: []int{123123},
		},
	}
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/v5/tasks").
		MatchParam("filter[creators][]", "123123").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	data, _, err := c.Tasks(f)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_TaskChange(t *testing.T) {
	c := client()

	f := Task{
		Text:        RandomString(15),
		PerformerID: user,
	}
	defer gock.Off()

	jr, _ := json.Marshal(f)
	p := url.Values{
		"task": {string(jr)},
	}

	gock.New(crmURL).
		Post("/tasks/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true, "id": 1}`)

	cr, sc, err := c.TaskCreate(f)
	if err != nil {
		t.Errorf("%v", err)
	}

	if sc != http.StatusCreated {
		t.Errorf("%v", err)
	}

	if cr.Success != true {
		t.Errorf("%v", err)
	}

	f.ID = cr.ID
	f.Commentary = RandomString(20)

	gock.New(crmURL).
		Get(fmt.Sprintf("/tasks/%d", f.ID)).
		Reply(200).
		BodyString(`{"success": true}`)

	gt, sg, err := c.Task(f.ID)
	if err != nil {
		t.Errorf("%v", err)
	}

	if sg != http.StatusOK {
		t.Errorf("%v", err)
	}

	if gt.Success != true {
		t.Errorf("%v", err)
	}

	jr, _ = json.Marshal(f)
	p = url.Values{
		"task": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/tasks/%d/edit", f.ID)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.TaskEdit(f)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_TaskChange_Fail(t *testing.T) {
	c := client()

	f := Task{
		Text:       RandomString(15),
		Commentary: RandomString(20),
	}

	defer gock.Off()

	jr, _ := json.Marshal(f)
	p := url.Values{
		"task": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/tasks/%d/edit", f.ID)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Task is not loaded", "ErrorsList": {"performerId": "This value should not be blank."}}`)

	data, _, err := c.TaskEdit(f)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_UsersUsers(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/users").
		MatchParam("filter[active]", "1").
		MatchParam("page", "1").
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.Users(UsersRequest{Filter: UsersFilter{Active: 1}, Page: 1})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_UsersUsers_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/users").
		MatchParam("filter[active]", "3").
		MatchParam("page", "1").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters", "ErrorsList": {"active": "he value you selected is not a valid choice."}}`)

	data, _, err := c.Users(UsersRequest{Filter: UsersFilter{Active: 3}, Page: 1})
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_UsersUser(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get(fmt.Sprintf("/users/%d", user)).
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.User(user)
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_UsersUser_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get(fmt.Sprintf("/users/%d", iCodeFail)).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Not found"}`)

	data, _, err := c.User(iCodeFail)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_UsersGroups(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/user-groups").
		MatchParam("page", "1").
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.UserGroups(UserGroupsRequest{Page: 1})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_UsersUpdate(t *testing.T) {
	c := client()

	defer gock.Off()

	p := url.Values{
		"status": {string("busy")},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/users/%d/status", user)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.UserStatus(user, "busy")
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_UsersUpdate_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	p := url.Values{
		"status": {string("busy")},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/users/%d/status", iCodeFail)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Not found"}`)

	data, _, err := c.UserStatus(iCodeFail, "busy")
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_StaticticsUpdate(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/statistic/update").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.StaticticsUpdate()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_Countries(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/couriers").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.Couriers()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CostGroups(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/cost-groups").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.CostGroups()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CostItems(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/cost-items").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.CostItems()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_Couriers(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/couriers").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.Couriers()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_DeliveryService(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/delivery-services").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.DeliveryServices()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_DeliveryTypes(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/delivery-types").
		Reply(200).
		BodyString(`{
		"success": true,
		"deliveryTypes": {
			"courier": {
				"name": "Доставка курьером",
				"code": "courier",
				"active": true,
				"paymentTypes": ["cash"],
				"isDynamicCostCalculation": true,
				"isAutoCostCalculation": true,
				"isAutoNetCostCalculation": true,
				"isCostDependsOnRegionAndWeightAndSum": true,
				"isCostDependsOnDateTime": true,
				"currency": "RUB",
				"defaultCost": 300,
				"defaultNetCost": 250,
				"description": "Курьерская доставка",
				"deliveryPaymentTypes": [
					{
						"code": "cash",
						"cod": false
					},
					{
						"code": "bank-card",
						"cod": false
					}
				],
				"integrationCode": "delivery-integration",
				"deliveryServices": ["service-1"],
				"defaultForCrm": true,
				"vatRate": "20",
				"defaultTariffCode": "express",
				"defaultTariffType": "courier",
				"defaultTariffName": "Экспресс",
				"sites": ["main"]
			}
		}
	}`)

	data, st, err := c.DeliveryTypes()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	assert.Equal(t, "Доставка курьером", data.DeliveryTypes["courier"].Name)
	assert.Equal(t, "courier", data.DeliveryTypes["courier"].Code)
	assert.True(t, data.DeliveryTypes["courier"].Active)
	assert.Equal(t, []string{"cash"}, data.DeliveryTypes["courier"].PaymentTypes)
	assert.True(t, data.DeliveryTypes["courier"].IsDynamicCostCalculation)
	assert.True(t, data.DeliveryTypes["courier"].IsAutoCostCalculation)
	assert.True(t, data.DeliveryTypes["courier"].IsAutoNetCostCalculation)
	assert.True(t, data.DeliveryTypes["courier"].IsCostDependsOnRegionAndWeightAndSum)
	assert.True(t, data.DeliveryTypes["courier"].IsCostDependsOnDateTime)
	assert.Equal(t, "RUB", data.DeliveryTypes["courier"].Currency)
	assert.Equal(t, float32(300), data.DeliveryTypes["courier"].DefaultCost)
	assert.Equal(t, float32(250), data.DeliveryTypes["courier"].DefaultNetCost)
	assert.Equal(t, "Курьерская доставка", data.DeliveryTypes["courier"].Description)
	assert.Equal(t, "cash", data.DeliveryTypes["courier"].DeliveryPaymentTypes[0].Code)
	assert.Equal(t, "bank-card", data.DeliveryTypes["courier"].DeliveryPaymentTypes[1].Code)
	assert.False(t, data.DeliveryTypes["courier"].DeliveryPaymentTypes[0].Cod)
	assert.False(t, data.DeliveryTypes["courier"].DeliveryPaymentTypes[1].Cod)
	assert.Equal(t, "delivery-integration", data.DeliveryTypes["courier"].IntegrationCode)
	assert.Equal(t, []string{"service-1"}, data.DeliveryTypes["courier"].DeliveryServices)
	assert.True(t, data.DeliveryTypes["courier"].DefaultForCrm)
	assert.Equal(t, "20", data.DeliveryTypes["courier"].VatRate)
	assert.Equal(t, "express", data.DeliveryTypes["courier"].DefaultTariffCode)
	assert.Equal(t, "courier", data.DeliveryTypes["courier"].DefaultTariffType)
	assert.Equal(t, "Экспресс", data.DeliveryTypes["courier"].DefaultTariffName)
	assert.Equal(t, []string{"main"}, data.DeliveryTypes["courier"].Sites)
}

func TestClient_LegalEntities(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/legal-entities").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.LegalEntities()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_MGChannels(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/mg-channels").
		Reply(http.StatusOK).
		BodyString(`{
			"success": true,
			"mgChannels": [{
				"id": 1,
				"externalId": 2,
				"type": "telegram",
				"name": "Telegram",
				"active": true,
				"allowedSendByPhone": true
			}]
		}`)

	data, st, err := c.MGChannels()
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, st)
	assert.True(t, data.Success)
	assert.Len(t, data.MGChannels, 1)
	assert.Equal(t, "Telegram", data.MGChannels[0].Name)
	assert.True(t, data.MGChannels[0].AllowedSendByPhone)
}

func TestClient_OrderMethods(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/order-methods").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.OrderMethods()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_OrderPaymentEdit(t *testing.T) {
	c := client()
	payment := Payment{
		ExternalID: RandomString(8),
	}

	defer gock.Off()

	jr, _ := json.Marshal(&payment)
	p := url.Values{
		"by":      {"externalId"},
		"payment": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/orders/payments/%s/edit", payment.ExternalID)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.OrderPaymentEdit(payment, "externalId")
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_OrderTypes(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/order-types").
		Reply(200).
		BodyString(`{
			"success": true,
			"orderTypes": {
				"ycp_order": {
					"name": "Yandex Checkout",
					"code": "ycp_order",
					"active": true,
					"ordering": 100
				}
			}
		}`)

	data, st, err := c.OrderTypes()
	require.NoError(t, err)
	require.Equal(t, http.StatusOK, st)
	require.True(t, data.Success)
	require.Contains(t, data.OrderTypes, "ycp_order")

	assert.Equal(t, OrderType{
		Name:     "Yandex Checkout",
		Code:     "ycp_order",
		Active:   true,
		Ordering: 100,
	}, data.OrderTypes["ycp_order"])
}

func TestClient_PaymentStatuses(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/payment-statuses").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.PaymentStatuses()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_PaymentTypes(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/payment-types").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.PaymentTypes()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_PriceTypes(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/price-types").
		Reply(200).
		BodyString(`
{
    "success": true,
    "priceTypes": [
        {
            "id": 1,
            "code": "base",
            "name": "Base",
            "active": true,
            "promo": false,
            "default": true,
            "geo": [],
            "groups": [],
            "ordering": 1,
            "currency": "MXN"
        },
        {
            "id": 4,
            "code": "cop",
            "name": "COP",
            "active": false,
            "promo": false,
            "default": false,
            "geo": [],
            "groups": [
                "manager_1"
            ],
            "ordering": 990,
            "currency": "MXN"
        },
        {
            "id": 2,
            "code": "promo_test",
            "name": "Promotional",
            "active": false,
            "promo": true,
            "default": false,
            "geo": [
                {
                    "country": "CO",
                    "regionId": "",
                    "region": "Todas las regiones",
                    "cityId": "",
                    "city": "All"
                },
                {
                    "country": "ES",
                    "regionId": "",
                    "region": "Todas las regiones",
                    "cityId": "",
                    "city": "All"
                },
                {
                    "country": "MX",
                    "regionId": "",
                    "region": "Todas las regiones",
                    "cityId": "",
                    "city": "All"
                }
            ],
            "groups": [],
            "ordering": 990,
            "currency": "MXN"
        },
        {
            "id": 3,
            "code": "wholesale",
            "name": "Wholesale",
            "active": false,
            "promo": true,
            "default": false,
            "description": "Solo para ventas al mayoreo con mas de 10 articulos.",
            "filterExpression": "order.quantity >= 1",
            "geo": [
                {
                    "country": "MX",
                    "regionId": "",
                    "region": "Todas las regiones",
                    "cityId": "",
                    "city": "All"
                }
            ],
            "groups": [],
            "ordering": 990,
            "currency": "MXN"
        }
    ]
}
`)

	data, st, err := c.PriceTypes()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_ProductStatuses(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/product-statuses").
		Reply(200).
		BodyString(`{
			"success": true,
			"productStatuses": [{
				"code": "available",
				"ordering": 10,
				"active": true,
				"createdAt": "2026-05-11 10:00:00",
				"orderStatusByProductStatus": "complete",
				"orderStatusForProductStatus": "assembled",
				"cancelStatus": false,
				"name": "Available"
			}]
		}`)

	data, st, err := c.ProductStatuses()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	assert.Len(t, data.ProductStatuses, 1)
	assert.Equal(t, "available", data.ProductStatuses[0].Code)
	assert.Equal(t, 10, data.ProductStatuses[0].Ordering)
	assert.True(t, data.ProductStatuses[0].Active)
	assert.Equal(t, "2026-05-11 10:00:00", data.ProductStatuses[0].CreatedAt)
	assert.Equal(t, "complete", data.ProductStatuses[0].OrderStatusByProductStatus)
	assert.Equal(t, "assembled", data.ProductStatuses[0].OrderStatusForProductStatus)
	assert.False(t, data.ProductStatuses[0].CancelStatus)
	assert.Equal(t, "Available", data.ProductStatuses[0].Name)
}

func TestClient_Statuses(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/statuses").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.Statuses()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_StatusGroups(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/status-groups").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.StatusGroups()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_Sites(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/sites").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.Sites()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_Stores(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/stores").
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.Stores()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_Subscriptions(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/reference/subscriptions").
		Reply(http.StatusOK).
		BodyString(`{
			"success": true,
			"subscriptions": [{
				"id": 10,
				"channel": "email",
				"code": "news",
				"name": "News",
				"active": true,
				"autoSubscribe": true,
				"ordering": 20
			}]
		}`)

	data, st, err := c.Subscriptions()
	assert.NoError(t, err)
	assert.Equal(t, http.StatusOK, st)
	assert.True(t, data.Success)
	assert.Len(t, data.Subscriptions, 1)
	assert.Equal(t, "email", data.Subscriptions[0].Channel)
	assert.True(t, data.Subscriptions[0].AutoSubscribe)
}

func TestClient_SubscriptionEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	subscription := Subscription{
		Channel:       "email",
		Code:          "news",
		Name:          "News",
		Active:        true,
		AutoSubscribe: true,
	}

	jr, _ := json.Marshal(&subscription)
	p := url.Values{
		"subscription": {string(jr)},
	}

	gock.New(crmURL).
		Post("/reference/subscriptions/email/news/edit").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(http.StatusCreated).
		BodyString(`{"success": true, "id": 10}`)

	data, st, err := c.SubscriptionEdit(subscription)
	assert.NoError(t, err)
	assert.Equal(t, http.StatusCreated, st)
	assert.True(t, data.Success)
	assert.Equal(t, 10, data.ID)
}

func TestClient_CostGroupItemEdit(t *testing.T) {
	c := client()

	uid := RandomString(4)

	costGroup := CostGroup{
		Code:   fmt.Sprintf("cost-gr-%s", uid),
		Active: false,
		Color:  "#da5c98",
		Name:   fmt.Sprintf("CostGroup-%s", uid),
	}

	defer gock.Off()

	jr, _ := json.Marshal(&costGroup)

	p := url.Values{
		"costGroup": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/api/v5/reference/cost-groups/%s/edit", costGroup.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	data, st, err := c.CostGroupEdit(costGroup)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	costItem := CostItem{
		Code:            fmt.Sprintf("cost-it-%s", uid),
		Name:            fmt.Sprintf("CostItem-%s", uid),
		Group:           fmt.Sprintf("cost-gr-%s", uid),
		Type:            "const",
		AppliesToOrders: true,
		Active:          false,
	}

	jr, _ = json.Marshal(&costItem)

	p = url.Values{
		"costItem": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/api/v5/reference/cost-items/%s/edit", costItem.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	idata, st, err := c.CostItemEdit(costItem)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if idata.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_CostGroupItemEdit_Fail(t *testing.T) {
	c := client()

	uid := RandomString(4)
	costGroup := CostGroup{
		Code:   fmt.Sprintf("cost-gr-%s", uid),
		Active: false,
		Name:   fmt.Sprintf("CostGroup-%s", uid),
	}

	defer gock.Off()

	jr, _ := json.Marshal(&costGroup)

	p := url.Values{
		"costGroup": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/cost-groups/%s/edit", costGroup.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	data, _, err := c.CostGroupEdit(costGroup)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}

	costItem := CostItem{
		Code:            fmt.Sprintf("666cost-it-%s", uid),
		Name:            fmt.Sprintf("CostItem-%s", uid),
		Group:           fmt.Sprintf("cost-gr-%s", uid),
		Type:            "const",
		AppliesToOrders: true,
		Active:          false,
	}

	jr, _ = json.Marshal(&costItem)

	p = url.Values{
		"costItem": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/cost-items/%s/edit", costItem.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	idata, st, err := c.CostItemEdit(costItem)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if idata.Success != false {
		t.Error(successFail)
	}
}

func TestClient_Courier(t *testing.T) {
	c := client()

	cur := Courier{
		Active:    true,
		Email:     fmt.Sprintf("%s@example.com", RandomString(5)),
		FirstName: RandomString(5),
		LastName:  RandomString(5),
	}

	defer gock.Off()

	jr, _ := json.Marshal(&cur)

	p := url.Values{
		"courier": {string(jr)},
	}

	gock.New(crmURL).
		Post("/api/v5/reference/couriers/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true, "id": 1}`)

	data, st, err := c.CourierCreate(cur)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	cur.ID = data.ID
	cur.Patronymic = RandomString(5)

	jr, _ = json.Marshal(&cur)

	p = url.Values{
		"courier": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/couriers/%d/edit", cur.ID)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	idata, st, err := c.CourierEdit(cur)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if idata.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_Courier_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	jr, _ := json.Marshal(&Courier{})

	p := url.Values{
		"courier": {string(jr)},
	}

	gock.New(crmURL).
		Post("/api/v5/reference/couriers/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the entity format", "ErrorsList": {"firstName": "Specify the first name"}}`)

	data, st, err := c.CourierCreate(Courier{})
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}

	cur := Courier{Patronymic: RandomString(5)}
	jr, _ = json.Marshal(&cur)

	p = url.Values{
		"courier": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/couriers/%d/edit", cur.ID)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "An attempt was made to edit a nonexistent record"}`)

	idata, st, err := c.CourierEdit(cur)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if idata.Success != false {
		t.Error(successFail)
	}
}

func TestClient_DeliveryServiceEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	deliveryService := DeliveryService{
		Active: false,
		Code:   RandomString(5),
		Name:   RandomString(5),
	}

	jr, _ := json.Marshal(&deliveryService)

	p := url.Values{
		"deliveryService": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/delivery-services/%s/edit", deliveryService.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true, "id": 1}`)

	data, st, err := c.DeliveryServiceEdit(deliveryService)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_DeliveryServiceEdit_Fail(t *testing.T) {
	c := client()
	defer gock.Off()

	deliveryService := DeliveryService{
		Active: false,
		Name:   RandomString(5),
	}

	jr, _ := json.Marshal(&deliveryService)

	p := url.Values{
		"deliveryService": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/delivery-services/%s/edit", deliveryService.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	data, st, err := c.DeliveryServiceEdit(deliveryService)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_DeliveryTypeEdit(t *testing.T) {
	c := client()

	x := []string{"cash", "bank-card"}

	defer gock.Off()

	deliveryType := DeliveryType{
		Active:        false,
		Code:          RandomString(5),
		Name:          RandomString(5),
		DefaultCost:   300,
		PaymentTypes:  x,
		DefaultForCrm: false,
	}

	jr, _ := json.Marshal(&deliveryType)

	p := url.Values{
		"deliveryType": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/delivery-types/%s/edit", deliveryType.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, st, err := c.DeliveryTypeEdit(deliveryType)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_DeliveryTypeEdit_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	deliveryType := DeliveryType{
		Active:        false,
		Name:          RandomString(5),
		DefaultCost:   300,
		PaymentTypes:  []string{"cash", "bank-card"},
		DefaultForCrm: false,
	}

	jr, _ := json.Marshal(&deliveryType)

	p := url.Values{
		"deliveryType": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/delivery-types/%s/edit", deliveryType.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	data, st, err := c.DeliveryTypeEdit(deliveryType)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_OrderMethodEdit(t *testing.T) {
	c := client()
	defer gock.Off()

	orderMethod := OrderMethod{
		Code:          RandomString(5),
		Name:          RandomString(5),
		Active:        false,
		DefaultForCRM: false,
	}

	jr, _ := json.Marshal(&orderMethod)

	p := url.Values{
		"orderMethod": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/order-methods/%s/edit", orderMethod.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, st, err := c.OrderMethodEdit(orderMethod)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_OrderMethodEdit_Fail(t *testing.T) {
	c := client()
	defer gock.Off()

	orderMethod := OrderMethod{
		Name:          RandomString(5),
		Active:        false,
		DefaultForCRM: false,
	}

	jr, _ := json.Marshal(&orderMethod)

	p := url.Values{
		"orderMethod": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/order-methods/%s/edit", orderMethod.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	data, st, err := c.OrderMethodEdit(orderMethod)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_OrderTypeEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	orderType := OrderType{
		Code:          RandomString(5),
		Name:          RandomString(5),
		Active:        true,
		DefaultForCRM: false,
		Ordering:      100,
	}

	p := url.Values{
		"orderType": {fmt.Sprintf(
			`{"name":"%s","code":"%s","active":true,"ordering":100}`,
			orderType.Name,
			orderType.Code,
		)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/order-types/%s/edit", orderType.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, st, err := c.OrderTypeEdit(orderType)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_OrderTypeEdit_Fail(t *testing.T) {
	c := client()
	defer gock.Off()

	orderType := OrderType{
		Name:          RandomString(5),
		Active:        false,
		DefaultForCRM: false,
	}
	jr, _ := json.Marshal(&orderType)

	p := url.Values{
		"orderType": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/order-types/%s/edit", orderType.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	data, st, err := c.OrderTypeEdit(orderType)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_PaymentStatusEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	paymentStatus := PaymentStatus{
		Code:            RandomString(5),
		Name:            RandomString(5),
		Active:          false,
		DefaultForCRM:   false,
		PaymentTypes:    []string{"cash"},
		PaymentComplete: false,
	}

	jr, _ := json.Marshal(&paymentStatus)

	p := url.Values{
		"paymentStatus": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/payment-statuses/%s/edit", paymentStatus.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, st, err := c.PaymentStatusEdit(paymentStatus)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_PaymentStatusEdit_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	paymentStatus := PaymentStatus{
		Name:            RandomString(5),
		Active:          false,
		DefaultForCRM:   false,
		PaymentTypes:    []string{"cash"},
		PaymentComplete: false,
	}
	jr, _ := json.Marshal(&paymentStatus)

	p := url.Values{
		"paymentStatus": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/payment-statuses/%s/edit", paymentStatus.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	data, st, err := c.PaymentStatusEdit(paymentStatus)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_PaymentTypeEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	paymentType := PaymentType{
		Code:          RandomString(5),
		Name:          RandomString(5),
		Active:        false,
		DefaultForCRM: false,
	}
	jr, _ := json.Marshal(&paymentType)

	p := url.Values{
		"paymentType": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/payment-types/%s/edit", paymentType.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, st, err := c.PaymentTypeEdit(paymentType)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_PaymentTypeEdit_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	paymentType := PaymentType{
		Name:          RandomString(5),
		Active:        false,
		DefaultForCRM: false,
	}
	jr, _ := json.Marshal(&paymentType)

	p := url.Values{
		"paymentType": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/payment-types/%s/edit", paymentType.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	data, st, err := c.PaymentTypeEdit(paymentType)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_PriceTypeEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	priceType := PriceType{
		Code:   RandomString(5),
		Name:   RandomString(5),
		Active: false,
	}
	jr, _ := json.Marshal(&priceType)

	p := url.Values{
		"priceType": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/price-types/%s/edit", priceType.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, st, err := c.PriceTypeEdit(priceType)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_PriceTypeEdit_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	priceType := PriceType{
		Name:   RandomString(5),
		Active: false,
	}
	jr, _ := json.Marshal(&priceType)

	p := url.Values{
		"priceType": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/price-types/%s/edit", priceType.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	data, st, err := c.PriceTypeEdit(priceType)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_ProductStatusEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	productStatus := ProductStatus{
		Code:         RandomString(5),
		Name:         RandomString(5),
		Active:       false,
		CancelStatus: false,
	}
	jr, _ := json.Marshal(&productStatus)

	p := url.Values{
		"productStatus": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/product-statuses/%s/edit", productStatus.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, st, err := c.ProductStatusEdit(productStatus)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_ProductStatusEdit_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	productStatus := ProductStatus{
		Name:         RandomString(5),
		Active:       false,
		CancelStatus: false,
	}
	jr, _ := json.Marshal(&productStatus)

	p := url.Values{
		"productStatus": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/product-statuses/%s/edit", productStatus.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	data, st, err := c.ProductStatusEdit(productStatus)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_StatusEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	status := Status{
		Code:   RandomString(5),
		Name:   RandomString(5),
		Active: false,
		Group:  "new",
	}
	jr, _ := json.Marshal(&status)

	p := url.Values{
		"status": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/statuses/%s/edit", status.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, st, err := c.StatusEdit(status)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_StatusEdit_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	status := Status{
		Name:   RandomString(5),
		Active: false,
		Group:  "new",
	}

	jr, _ := json.Marshal(&status)

	p := url.Values{
		"status": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/statuses/%s/edit", status.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	data, st, err := c.StatusEdit(status)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_SiteEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	site := Site{
		Code:        RandomString(5),
		Name:        RandomString(5),
		URL:         fmt.Sprintf("https://%s.example.com", RandomString(4)),
		LoadFromYml: false,
	}
	jr, _ := json.Marshal(&site)

	p := url.Values{
		"site": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/sites/%s/edit", site.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, _, err := c.SiteEdit(site)
	if err != nil {
		t.Errorf("%v", err)
	}

	if data.Success == false {
		t.Errorf("%v", err)
	}
}

func TestClient_SiteEdit_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	site := Site{
		Code:        RandomString(5),
		Name:        RandomString(5),
		LoadFromYml: false,
	}

	jr, _ := json.Marshal(&site)

	p := url.Values{
		"site": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/sites/%s/edit", site.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(405).
		BodyString(`{"success": false, "errorMsg": "Method Not Allowed"}`)

	data, _, err := c.SiteEdit(site)
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_StoreEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	store := Store{
		Code:          RandomString(5),
		Name:          RandomString(5),
		Active:        false,
		Type:          "store-type-warehouse",
		InventoryType: "integer",
	}

	jr, _ := json.Marshal(&store)

	p := url.Values{
		"store": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/stores/%s/edit", store.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, st, err := c.StoreEdit(store)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_StoreEdit_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	store := Store{
		Name:          RandomString(5),
		Active:        false,
		Type:          "store-type-warehouse",
		InventoryType: "integer",
	}

	jr, _ := json.Marshal(&store)

	p := url.Values{
		"store": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/reference/stores/%s/edit", store.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	data, st, err := c.StoreEdit(store)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_Units(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/api/v5/reference/units").
		Reply(200).
		BodyString(`{"success": true, "units": []}`)

	data, st, err := c.Units()
	if err != nil {
		t.Errorf("%v", err)
	}

	if st != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_UnitsEdit(t *testing.T) {
	c := client()

	defer gock.Off()

	unit := Unit{
		Code:    RandomString(5),
		Name:    RandomString(5),
		Sym:     RandomString(2),
		Default: false,
		Active:  true,
	}

	jr, _ := json.Marshal(&unit)

	p := url.Values{
		"unit": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/api/v5/reference/units/%s/edit", unit.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true}`)

	data, st, err := c.UnitEdit(unit)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[st] {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_UnitEdit_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	unit := Unit{
		Name:   RandomString(5),
		Active: false,
	}

	jr, _ := json.Marshal(&unit)

	p := url.Values{
		"unit": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/api/v5/reference/units/%s/edit", unit.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Method not found"}`)

	data, st, err := c.UnitEdit(unit)
	if err == nil {
		t.Error("Error must be return")
	}

	if st < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_PackChange(t *testing.T) {
	c := client()
	defer gock.Off()

	pack := Pack{
		Store:    "test-store",
		ItemID:   123,
		Quantity: 1,
	}

	jr, _ := json.Marshal(&pack)

	pr := url.Values{
		"pack": {string(jr)},
	}

	gock.New(crmURL).
		Post("/orders/packs/create").
		MatchType("url").
		BodyString(pr.Encode()).
		Reply(201).
		BodyString(`{"success": true, "id": 1}`)

	p, status, err := c.PackCreate(pack)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusCreated {
		t.Errorf("%v", err)
	}

	if p.Success != true {
		t.Errorf("%v", err)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/orders/packs/%d", p.ID)).
		Reply(200).
		BodyString(`{"success": true}`)

	s, status, err := c.Pack(p.ID)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if s.Success != true {
		t.Errorf("%v", err)
	}

	jr, _ = json.Marshal(&Pack{ID: p.ID, Quantity: 2})

	pr = url.Values{
		"pack": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/orders/packs/%d/edit", p.ID)).
		MatchType("url").
		BodyString(pr.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	e, status, err := c.PackEdit(Pack{ID: p.ID, Quantity: 2})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if e.Success != true {
		t.Errorf("%v", err)
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/orders/packs/%d/delete", p.ID)).
		MatchType("url").
		Reply(200).
		BodyString(`{"success": true}`)

	d, status, err := c.PackDelete(p.ID)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if d.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_PackChange_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	pack := Pack{
		Store:    "test-store",
		ItemID:   iCodeFail,
		Quantity: 1,
	}

	jr, _ := json.Marshal(&pack)

	pr := url.Values{
		"pack": {string(jr)},
	}

	gock.New(crmURL).
		Post("/orders/packs/create").
		MatchType("url").
		BodyString(pr.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the entity format"}`)

	p, status, err := c.PackCreate(pack)
	if err == nil {
		t.Errorf("%v", err)
	}

	if status < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if p.Success != false {
		t.Error(successFail)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/orders/packs/%d", iCodeFail)).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the entity format"}`)

	s, status, err := c.Pack(iCodeFail)
	if err == nil {
		t.Error("Error must be return")
	}

	if s.Success != false {
		t.Error(successFail)
	}

	jr, _ = json.Marshal(&Pack{ID: iCodeFail, Quantity: 2})

	pr = url.Values{
		"pack": {string(jr)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/orders/packs/%d/edit", iCodeFail)).
		MatchType("url").
		BodyString(pr.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Pack with id 123123 not found"}`)

	e, status, err := c.PackEdit(Pack{ID: iCodeFail, Quantity: 2})
	if err == nil {
		t.Error("Error must be return")
	}

	if e.Success != false {
		t.Error(successFail)
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/orders/packs/%d/delete", iCodeFail)).
		MatchType("url").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Pack not found"}`)

	d, status, err := c.PackDelete(iCodeFail)
	if err == nil {
		t.Errorf("%v", err)
	}

	if d.Success != false {
		t.Error(successFail)
	}
}

func TestClient_PacksHistory(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/orders/packs/history").
		MatchParam("filter[sinceId]", "5").
		Reply(200).
		BodyString(`{"success": true, "history": [{"id": 1}]}`)

	data, status, err := c.PacksHistory(PacksHistoryRequest{Filter: OrdersHistoryFilter{SinceID: 5}})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if len(data.History) == 0 {

		t.Errorf("%v", err)
	}
}

func TestClient_PacksHistory_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/orders/packs/history").
		MatchParam("filter[startDate]", "2020-13-12").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	data, _, err := c.PacksHistory(PacksHistoryRequest{Filter: OrdersHistoryFilter{StartDate: "2020-13-12"}})
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_Packs(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/orders/packs").
		MatchParam("page", "1").
		MatchParam("filter[stores][]", "main").
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.Packs(PacksRequest{Filter: PacksFilter{Stores: []string{"main"}}, Page: 1})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_Packs_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/orders/packs").
		MatchParam("filter[shipmentDateFrom]", "2020-13-12").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	data, _, err := c.Packs(PacksRequest{Filter: PacksFilter{ShipmentDateFrom: "2020-13-12"}})
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_Inventories(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/store/inventories").
		MatchParam("filter[details]", "1").
		MatchParam("page", "1").
		Reply(200).
		BodyString(`{"success": true, "id": 1}`)

	data, status, err := c.Inventories(InventoriesRequest{Filter: InventoriesFilter{Details: 1}, Page: 1})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_Inventories_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/store/inventories").
		MatchParam("filter[sites][]", codeFail).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	data, _, err := c.Inventories(InventoriesRequest{Filter: InventoriesFilter{Sites: []string{codeFail}}})
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_StoreInventories(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/store/inventories").
		MatchParam("filter[details]", "1").
		MatchParam("filter[productActive]", "1").
		MatchParam("filter[offerActive]", "1").
		MatchParam("filter[productExternalIds][]", "product-1").
		MatchParam("filter[offerExternalId][]", "offer-1").
		MatchParam("limit", "250").
		Reply(http.StatusOK).
		BodyString(`{
			"success": true,
			"offers": [{
				"id": 76,
				"externalId": "offer-1",
				"xmlId": "xml-1",
				"quantity": 5,
				"stores": [{"store": "main", "quantity": 5, "purchasePrice": 10}]
			}]
		}`)

	data, status, err := c.StoreInventories(StoreInventoriesRequest{
		Filter: InventoriesFilter{
			Details:            1,
			ProductActive:      1,
			ProductExternalIDs: []string{"product-1"},
			OfferActive:        1,
			OfferExternalID:    []string{"offer-1"},
		},
		Limit: 250,
	})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	assert.True(t, data.Success)
	assert.Len(t, data.Offers, 1)
	assert.Equal(t, "main", data.Offers[0].Stores[0].Store)
}

func TestClient_Segments(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/segments").
		Reply(200).
		BodyString(`{"success": true, "id": 1}`)

	data, status, err := c.Segments(SegmentsRequest{})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_Settings(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/settings").
		Reply(200).
		BodyString(`{
  "success": true,
  "settings": {
    "default_currency": {
      "value": "RUB",
      "updated_at": "2019-02-13 13:57:20"
    },
    "system_language": {
      "value": "RU",
      "updated_at": "2019-02-13 14:02:23"
    },
    "timezone": {
      "value": "Europe/Moscow",
      "updated_at": "2019-02-13 13:57:20"
    },
	"work_times": [
	  {
		"day_type": "Monday",
		"start_time": "08:00",
		"end_time": "18:30",
		"lunch_start_time": "15:00",
		"lunch_end_time": "16:00"
	  },
	  {
		"day_type": "Tuesday",
		"start_time": "09:00",
		"end_time": "17:00",
		"lunch_start_time": "13:00",
		"lunch_end_time": "14:00"
	  }
    ],
	"non_working_days": [
      {
        "start_date": "01.02",
        "end_date": "01.07"
      },
      {
        "start_date": "12.31",
        "end_date": "12.31"
      }
    ]
  }
}
`)

	data, status, err := c.Settings()
	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if data.Settings.DefaultCurrency.Value != "RUB" {
		t.Errorf("Invalid default_currency value: %v", data.Settings.DefaultCurrency.Value)
	}

	if data.Settings.SystemLanguage.Value != "RU" {
		t.Errorf("Invalid system_language value: %v", data.Settings.SystemLanguage.Value)
	}

	if data.Settings.Timezone.Value != "Europe/Moscow" {
		t.Errorf("Invalid timezone value: %v", data.Settings.Timezone.Value)
	}

	if data.Settings.WorkTimes[0].DayType != "Monday" {
		t.Errorf("Invalid work times: %v", data.Settings.WorkTimes[0].DayType)
	}

	if data.Settings.NonWorkingDays[0].StartDate != "01.02" {
		t.Errorf("Invalid excluded days: %v", data.Settings.NonWorkingDays[0].StartDate)
	}
}

func TestClient_Segments_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/segments").
		MatchParam("filter[active]", "3").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	data, _, err := c.Segments(SegmentsRequest{Filter: SegmentsFilter{Active: 3}})
	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_IntegrationModule(t *testing.T) {
	c := client()

	name := RandomString(5)
	code := RandomString(8)

	defer gock.Off()

	integrationModule := IntegrationModule{
		Code:            code,
		IntegrationCode: code,
		Active:          new(bool),
		Name:            fmt.Sprintf("Integration module %s", name),
		AccountURL:      fmt.Sprintf("http://example.com/%s/account", name),
		BaseURL:         fmt.Sprintf("http://example.com/%s", name),
		ClientID:        RandomString(10),
		Logo:            "https://cdn.worldvectorlogo.com/logos/github-icon.svg",
		Integrations: &Integrations{
			MgBot: &MgBot{
				RefreshToken: true,
			},
			MgTransport: &MgTransport{
				WebhookURL:   "https://loc.example.local/webhook",
				RefreshToken: true,
			},
			Delivery: &Delivery{
				StatusList: []DeliveryStatus{
					{
						Code:            "st1",
						Name:            "st1",
						IsEditable:      true,
						IsError:         true,
						IsPreprocessing: false,
					},
					{
						Code:            "st2",
						Name:            "st2",
						IsEditable:      false,
						IsError:         false,
						IsPreprocessing: false,
					},
				},
			},
		},
	}

	integrations, err := json.Marshal(integrationModule.Integrations)
	assert.NoError(t, err)

	jsonData := fmt.Sprintf(
		`{"code":"%s","integrationCode":"%s","active":false,"name":"%s","logo":"%s","clientId":"%s","baseUrl":"%s","accountUrl":"%s","integrations":%s}`,
		code,
		code,
		integrationModule.Name,
		integrationModule.Logo,
		integrationModule.ClientID,
		integrationModule.BaseURL,
		integrationModule.AccountURL,
		integrations,
	)

	pr := url.Values{
		"integrationModule": {jsonData},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/integration-modules/%s/edit", integrationModule.Code)).
		MatchType("url").
		BodyString(pr.Encode()).
		Reply(201).
		BodyString(`{
			"success": true,
			"info": {
				"deliveryType": {
					"id": 38,
					"code": "sdek-v-2-podkliuchenie-1"
				},
				"billingInfo": {
					"price": 0,
					"currency": {
						"name": "Рубль",
						"shortName": "руб.",
						"code": "RUB"
					},
					"billingType": "fixed"
				}
			}
		}`)

	m, status, err := c.IntegrationModuleEdit(integrationModule)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusCreated {
		t.Errorf("%v", err)
	}

	if m.Success != true {
		t.Errorf("%v", err)
	}

	assert.Equal(t, 38, m.Info.DeliveryTypeInfo.ID)
	assert.Equal(t, "sdek-v-2-podkliuchenie-1", m.Info.DeliveryTypeInfo.Code)
	require.NotNil(t, m.Info.BillingInfo)
	require.NotNil(t, m.Info.BillingInfo.Currency)
	assert.Equal(t, "RUB", m.Info.BillingInfo.Currency.Code)

	gock.New(crmURL).
		Get(fmt.Sprintf("/integration-modules/%s", code)).
		Reply(200).
		BodyString(`{"success": true}`)

	g, status, err := c.IntegrationModule(code)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if g.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_IntegrationModule_InfoArray(t *testing.T) {
	c := client()

	code := RandomString(8)

	defer gock.Off()

	integrationModule := IntegrationModule{
		Code:            code,
		IntegrationCode: code,
	}

	jsonData := fmt.Sprintf(
		`{"code":"%s","integrationCode":"%s"}`,
		code,
		code,
	)

	pr := url.Values{
		"integrationModule": {jsonData},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/integration-modules/%s/edit", integrationModule.Code)).
		MatchType("url").
		BodyString(pr.Encode()).
		Reply(200).
		BodyString(`{"success": true, "info": []}`)

	m, status, err := c.IntegrationModuleEdit(integrationModule)
	require.NoError(t, err)
	assert.Equal(t, http.StatusOK, status)
	assert.True(t, m.Success)
	assert.Equal(t, ResponseInfo{}, m.Info)
}

func TestClient_IntegrationModule_Fail(t *testing.T) {
	c := client()

	name := RandomString(5)
	code := RandomString(8)

	defer gock.Off()

	active := new(bool)
	*active = true

	integrationModule := IntegrationModule{
		IntegrationCode: code,
		Active:          active,
		Name:            fmt.Sprintf("Integration module %s", name),
		AccountURL:      fmt.Sprintf("http://example.com/%s/account", name),
		BaseURL:         fmt.Sprintf("http://example.com/%s", name),
		ClientID:        RandomString(10),
		Logo:            "https://cdn.worldvectorlogo.com/logos/github-icon.svg",
	}

	jsonData := fmt.Sprintf(
		`{"integrationCode":"%s","active":true,"name":"%s","logo":"%s","clientId":"%s","baseUrl":"%s","accountUrl":"%s"}`,
		code, integrationModule.Name, integrationModule.Logo, integrationModule.ClientID, integrationModule.BaseURL, integrationModule.AccountURL,
	)

	pr := url.Values{
		"integrationModule": {jsonData},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/integration-modules/%s/edit", integrationModule.Code)).
		MatchType("url").
		BodyString(pr.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	m, status, err := c.IntegrationModuleEdit(integrationModule)
	if err == nil {
		t.Error("Error must be return")
	}

	if status < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if m.Success != false {
		t.Error(successFail)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/integration-modules/%s", code)).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	g, status, err := c.IntegrationModule(code)
	if err == nil {
		t.Error("Error must be return")
	}

	if g.Success != false {
		t.Error(successFail)
	}
}

func TestClient_ProductsGroup(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/store/product-groups").
		MatchParam("filter[active]", "1").
		Reply(200).
		BodyString(`{"success": true}`)

	g, status, err := c.ProductsGroup(ProductsGroupsRequest{
		Filter: ProductsGroupsFilter{
			Active: 1,
		},
	})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if g.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_ProductsGroup_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/store/product-groups").
		MatchParam("filter[active]", "3").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	g, status, err := c.ProductsGroup(ProductsGroupsRequest{
		Filter: ProductsGroupsFilter{
			Active: 3,
		},
	})
	if err == nil {
		t.Error("Error must be return")
	}

	if status < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if g.Success != false {
		t.Error(successFail)
	}
}

func TestClient_Products(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/store/products").
		MatchParam("filter[active]", "1").
		MatchParam("filter[minPrice]", "1").
		MatchParam("filter[urlLike]", "https://test.com/path/to/resource").
		Reply(200).
		BodyString(`{"success": true}`)

	g, status, err := c.Products(ProductsRequest{
		Filter: ProductsFilter{
			Active:   1,
			MinPrice: 1,
			URLLike:  "https://test.com/path/to/resource",
		},
	})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if g.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_StoreProducts(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/store/products").
		MatchParam("filter[groups][]", "10").
		MatchParam("filter[catalogs][]", "2").
		MatchParam("filter[externalIds][]", "product-external-id").
		MatchParam("filter[articles][]", "product-article").
		MatchParam("filter[offerXmlId]", "offer-xml-id").
		MatchParam("filter[groupExternalId]", "group-external-id").
		MatchParam("filter[sinceUpdatedAt]", "2026-05-06 12:00:00").
		MatchParam("filter[sinceId]", "75").
		MatchParam("filter[productType]", "product").
		MatchParam("filter[markable]", "1").
		Reply(http.StatusOK).
		BodyString(`{
			"success": true,
			"products": [{
				"id": 222,
				"catalogId": 2,
				"type": "product",
				"externalId": "product-external-id",
				"groups": [{"id": 10, "externalId": "group-external-id"}],
				"offers": [{"id": 76, "xmlId": "offer-xml-id"}],
				"markingProvider": "chestny_znak"
			}]
		}`)

	g, status, err := c.StoreProducts(StoreProductsRequest{
		Filter: ProductsFilter{
			Groups:          []int{10},
			Catalogs:        []int{2},
			ExternalIDs:     []string{"product-external-id"},
			Articles:        []string{"product-article"},
			OfferXMLID:      "offer-xml-id",
			GroupExternalID: "group-external-id",
			SinceUpdatedAt:  "2026-05-06 12:00:00",
			SinceID:         75,
			ProductType:     "product",
			Markable:        1,
		},
	})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	assert.True(t, g.Success)
	assert.Len(t, g.Products, 1)
	assert.Equal(t, "group-external-id", g.Products[0].Groups[0].ExternalID)
	assert.Equal(t, "offer-xml-id", g.Products[0].Offers[0].XMLID)
	assert.Equal(t, "chestny_znak", g.Products[0].MarkingProvider)
}

func TestClient_Products_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/store/products").
		MatchParam("filter[active]", "3").
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	g, status, err := c.Products(ProductsRequest{
		Filter: ProductsFilter{Active: 3},
	})
	if err == nil {
		t.Error("Error must be return")
	}

	if status < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if g.Success != false {
		t.Error(successFail)
	}
}

func TestClient_ProductsProperties(t *testing.T) {
	c := client()

	sites := make([]string, 1)
	sites[0] = os.Getenv("RETAILCRM_SITE")

	defer gock.Off()

	gock.New(crmURL).
		Get("/store/products/properties").
		MatchParam("filter[sites][]", sites[0]).
		Reply(200).
		BodyString(`{"success": true}`)

	g, status, err := c.ProductsProperties(ProductsPropertiesRequest{
		Filter: ProductsPropertiesFilter{
			Sites: sites,
		},
	})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if g.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_ProductsPropertiesValues(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/store/products/properties/values").
		MatchParam("filter[propertyCode]", "color").
		MatchParam("filter[propertyName]", "Color").
		MatchParam("filter[groups][]", "10").
		MatchParam("limit", "20").
		MatchParam("page", "1").
		Reply(http.StatusOK).
		BodyString(`{
			"success": true,
			"productPropertyValues": [{
				"property": {"code": "color", "name": "Color"},
				"value": "red",
				"offersCount": 2
			}]
		}`)

	g, status, err := c.ProductsPropertiesValues(ProductsPropertiesValuesRequest{
		Filter: ProductsPropertiesValuesFilter{
			PropertyCode: "color",
			PropertyName: "Color",
			Groups:       []int{10},
		},
		Limit: 20,
		Page:  1,
	})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	assert.True(t, g.Success)
	assert.Len(t, g.ProductPropertyValues, 1)
	assert.Equal(t, "color", g.ProductPropertyValues[0].Property.Code)
	assert.Equal(t, "red", g.ProductPropertyValues[0].Value)
	assert.Equal(t, 2, g.ProductPropertyValues[0].OffersCount)
}

func TestClient_DeliveryTracking(t *testing.T) {
	c := client()

	defer gock.Off()

	p := url.Values{
		"statusUpdate": {`[{"deliveryId":"123","cost":99.5,"history":[{"code":"1","updatedAt":"2020-01-01T00:00:00:000"}],"extraData":{"gate":"A1"}}]`},
	}

	gock.New(crmURL).
		Post("/delivery/generic/subcode/tracking").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	g, status, err := c.DeliveryTracking([]DeliveryTrackingRequest{{
		DeliveryID: "123",
		Cost:       99.5,
		History: []DeliveryHistoryRecord{{
			Code:      "1",
			UpdatedAt: "2020-01-01T00:00:00:000",
		}},
		ExtraData: map[string]string{"gate": "A1"},
	}}, "subcode")

	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if g.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_DeliveryShipments(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/delivery/shipments").
		MatchParam("filter[dateFrom]", "2017-10-10").
		Reply(200).
		BodyString(`{"success": true}`)

	g, status, err := c.DeliveryShipments(DeliveryShipmentsRequest{
		Filter: ShipmentFilter{
			DateFrom: "2017-10-10",
		},
	})
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if g.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_DeliveryShipments_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/delivery/shipments").
		MatchParam("filter[stores][]", codeFail).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	g, status, err := c.DeliveryShipments(DeliveryShipmentsRequest{
		Filter: ShipmentFilter{
			Stores: []string{codeFail},
		},
	})
	if err == nil {
		t.Error("Error must be return")
	}

	if status < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if g.Success != false {
		t.Error(successFail)
	}
}

func TestClient_DeliveryCalculate(t *testing.T) {
	defer gock.Off()

	req := DeliveryCalculateRequest{
		DeliveryTypeCodes: []string{"courier", "pickup"},
		Order: DeliveryCalculateOrder{
			Weight: 1.2,
			Length: 10,
			Width:  20,
			Height: 30,
			Items: []DeliveryCalculateOrderProduct{
				{
					InitialPrice:          1000,
					DiscountManualAmount:  100,
					DiscountManualPercent: 5,
					Quantity:              2,
				},
			},
			Delivery: &DeliveryCalculateSerializedDelivery{
				Date: "2024-01-02",
				Time: &DeliveryTime{
					From: "10:00",
					To:   "18:00",
				},
				Address: &Address{
					City:     "Москва",
					Street:   "Ленина",
					Building: "1",
				},
			},
		},
	}

	orderJSON, err := json.Marshal(req.Order)
	assert.NoError(t, err)

	deliveryTypeCodesJSON, err := json.Marshal(req.DeliveryTypeCodes)
	assert.NoError(t, err)

	p := url.Values{
		"deliveryTypeCodes": {string(deliveryTypeCodesJSON)},
		"order":             {string(orderJSON)},
	}

	gock.New(crmURL).
		Post(prefix + "/delivery/calculate").
		BodyString(p.Encode()).
		Reply(http.StatusOK).
		BodyString(`{
			"success": true,
			"calculations": [{"code": "courier", "available": true, "vatRate": "20", "cost": 350.5}],
			"failedCalculations": [{"code": "pickup", "reason": "delivery_type_unavailable", "message": "Delivery type is unavailable"}]
		}`)

	res, status, err := client().DeliveryCalculate(req)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	assert.True(t, res.Success)
	assert.Len(t, res.Calculations, 1)
	assert.Equal(t, "courier", res.Calculations[0].Code)
	assert.True(t, res.Calculations[0].Available)
	assert.Equal(t, "20", res.Calculations[0].VatRate)
	assert.Equal(t, float32(350.5), res.Calculations[0].Cost)
	assert.Len(t, res.FailedCalculations, 1)
	assert.Equal(t, "pickup", res.FailedCalculations[0].Code)
	assert.Equal(t, "delivery_type_unavailable", res.FailedCalculations[0].Reason)
	assert.Equal(t, "Delivery type is unavailable", res.FailedCalculations[0].Message)
}

func TestClient_DeliveryCalculate_Fail(t *testing.T) {
	defer gock.Off()

	req := DeliveryCalculateRequest{
		DeliveryTypeCodes: []string{codeFail},
		Order: DeliveryCalculateOrder{
			Delivery: &DeliveryCalculateSerializedDelivery{
				Address: &Address{
					City: "Москва",
				},
			},
		},
	}

	orderJSON, err := json.Marshal(req.Order)
	assert.NoError(t, err)

	deliveryTypeCodesJSON, err := json.Marshal(req.DeliveryTypeCodes)
	assert.NoError(t, err)

	p := url.Values{
		"deliveryTypeCodes": {string(deliveryTypeCodesJSON)},
		"order":             {string(orderJSON)},
	}

	gock.New(crmURL).
		Post(prefix + "/delivery/calculate").
		BodyString(p.Encode()).
		Reply(http.StatusBadRequest).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	res, status, err := client().DeliveryCalculate(req)

	if err == nil {
		t.Error("Error must be return")
	}

	if status < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if res.Success != false {
		t.Error(successFail)
	}
}

func TestClient_Cost(t *testing.T) {
	c := client()

	costRecord := CostRecord{
		DateFrom: "2018-04-02",
		DateTo:   "2018-04-02",
		Summ:     124,
		CostItem: "seo",
	}

	defer gock.Off()

	str, _ := json.Marshal(costRecord)

	p := url.Values{
		"cost": {string(str)},
	}

	gock.New(crmURL).
		Post("/costs/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true, "id": 123}`)

	data, status, err := c.CostCreate(costRecord)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	id := data.ID

	gock.New(crmURL).
		Get("/costs").
		MatchParam("filter[ids][]", strconv.Itoa(id)).
		MatchParam("limit", "20").
		MatchParam("page", "1").
		Reply(200).
		BodyString(`{"success": true}`)

	costs, status, err := c.Costs(CostsRequest{
		Filter: CostsFilter{
			IDs: []int{id},
		},
		Limit: 20,
		Page:  1,
	})

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if costs.Success != true {
		t.Errorf("%v", err)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/costs/%d", id)).
		Reply(200).
		BodyString(`{"success": true}`)

	cost, status, err := c.Cost(id)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if cost.Success != true {
		t.Errorf("%v", err)
	}

	costRecord.DateFrom = "2018-04-09"
	costRecord.DateTo = "2018-04-09"
	costRecord.Summ = 421

	str, _ = json.Marshal(costRecord)

	p = url.Values{
		"cost": {string(str)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/costs/%d/edit", id)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	costEdit, status, err := c.CostEdit(id, costRecord)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if costEdit.Success != true {
		t.Errorf("%v", err)
	}

	j, _ := json.Marshal(&id)

	p = url.Values{
		"costs": {string(j)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/costs/%d/delete", id)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	costDelete, status, err := c.CostDelete(id)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if costDelete.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_Cost_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	costRecord := CostRecord{
		DateFrom: "2018-13-13",
		DateTo:   "2012-04-02",
		Summ:     124,
		CostItem: "seo",
	}

	str, _ := json.Marshal(costRecord)

	p := url.Values{
		"cost": {string(str)},
	}

	gock.New(crmURL).
		Post("/costs/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Cost is not loaded"}`)

	data, _, err := c.CostCreate(costRecord)
	if err == nil {
		t.Error("Error must be return")
	}

	if err == nil {
		t.Errorf("%v", err)
	}

	id := data.ID

	gock.New(crmURL).
		Get("/costs").
		MatchParam("filter[sites][]", codeFail).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	costs, status, err := c.Costs(CostsRequest{
		Filter: CostsFilter{Sites: []string{codeFail}},
	})
	if err == nil {
		t.Errorf("%v", err)
	}

	if status < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if costs.Success != false {
		t.Error(successFail)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/costs/%d", id)).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Not found"}`)

	cost, status, err := c.Cost(id)
	if err == nil {
		t.Errorf("%v", err)
	}

	if cost.Success != false {
		t.Error(successFail)
	}

	costRecord.DateFrom = "2020-13-12"
	costRecord.DateTo = "2012-04-09"
	costRecord.Summ = 421
	costRecord.Sites = []string{codeFail}

	str, _ = json.Marshal(costRecord)

	p = url.Values{
		"cost": {string(str)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/costs/%d/edit", id)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Cost is not loaded"}`)

	costEdit, status, err := c.CostEdit(id, costRecord)
	if err == nil {
		t.Errorf("%v", err)
	}

	if costEdit.Success != false {
		t.Error(successFail)
	}

	j, _ := json.Marshal(&id)

	p = url.Values{
		"costs": {string(j)},
	}
	gock.New(crmURL).
		Post(fmt.Sprintf("/costs/%d/delete", id)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Not found"}`)

	costDelete, status, err := c.CostDelete(id)
	if err == nil {
		t.Errorf("%v", err)
	}

	if costDelete.Success != false {
		t.Error(successFail)
	}
}

func TestClient_CostsUpload(t *testing.T) {
	c := client()

	defer gock.Off()

	costsUpload := []CostRecord{
		{
			Source:   nil,
			DateFrom: "2018-04-02",
			DateTo:   "2018-04-02",
			Summ:     124,
			CostItem: "seo",
			Order:    nil,
		},
		{
			Source:   nil,
			DateFrom: "2018-04-03",
			DateTo:   "2018-04-03",
			Summ:     125,
			CostItem: "seo",
			Order:    nil,
			Sites:    []string{"retailcrm-ru"},
		},
	}

	j, _ := json.Marshal(&costsUpload)

	p := url.Values{
		"costs": {string(j)},
	}

	gock.New(crmURL).
		Post("/costs/upload").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true, "uploadedCosts": [1, 2]}`)

	data, status, err := c.CostsUpload(costsUpload)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}

	ids := data.UploadedCosts

	j, _ = json.Marshal(&ids)

	p = url.Values{
		"ids": {string(j)},
	}

	gock.New(crmURL).
		Post("/costs/delete").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	costsDelete, status, err := c.CostsDelete(ids)
	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if costsDelete.Success != true {

		t.Errorf("%v", err)
	}
}

func TestClient_CostsUpload_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	costsUpload := []CostRecord{
		{
			Source:   nil,
			DateFrom: "2018-04-03",
			DateTo:   "2018-04-03",
			Summ:     125,
			CostItem: "seo",
			Order:    nil,
			Sites:    []string{codeFail},
		},
	}

	j, _ := json.Marshal(&costsUpload)

	p := url.Values{
		"costs": {string(j)},
	}

	gock.New(crmURL).
		Post("/costs/upload").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(460).
		BodyString(`{"success": false, "errorMsg": "Costs are loaded with ErrorsList"}`)

	data, _, err := c.CostsUpload(costsUpload)
	if err == nil {
		t.Errorf("%v", err)
	}

	if data.Success != false {
		t.Error(successFail)
	}

	ids := data.UploadedCosts

	j, _ = json.Marshal(&ids)

	p = url.Values{
		"ids": {string(j)},
	}

	gock.New(crmURL).
		Post("/costs/delete").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Expected array, but got NULL: null"}`)

	costsDelete, status, err := c.CostsDelete(ids)
	if err == nil {
		t.Errorf("%v", err)
	}

	if status < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if costsDelete.Success != false {
		t.Error(successFail)
	}
}

func TestClient_Files(t *testing.T) {
	c := client()
	fileID := 14925

	defer gock.Off()

	gock.New(crmURL).
		Get("/files").
		MatchParam("filter[ids][]", strconv.Itoa(fileID)).
		MatchParam("limit", "20").
		MatchParam("page", "1").
		Reply(200).
		BodyString(`{"success": true,"pagination": {"limit": 20,"totalCount": 0,"currentPage": 1,"totalPageCount": 0},"files": []}`)

	_, status, err := c.Files(FilesRequest{
		Limit: 20,
		Page:  1,
		Filter: FilesFilter{
			Ids: []int{fileID},
		},
	})

	if status != 200 {
		t.Errorf("%v %v", err.Error(), err)
	}
}

func TestClient_FileUpload(t *testing.T) {
	c := client()
	file := strings.NewReader(`test file contents`)

	defer gock.Off()

	gock.New(crmURL).
		Post("/files/upload").
		Reply(200).
		BodyString(`{"success": true, "file": {"id": 1}}`)

	data, status, err := c.FileUpload(file)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if data.File.ID != 1 {
		t.Error("invalid file id")
	}
}

func TestClient_FileUploadFail(t *testing.T) {
	c := client()
	file := strings.NewReader(`test file contents`)

	defer gock.Off()

	gock.New(crmURL).
		Post("/files/upload").
		Reply(400).
		BodyString(`{"success":false,"errorMsg":"Your account doesn't have enough money to upload files."}`)

	_, status, err := c.FileUpload(file)
	if err == nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusBadRequest {
		t.Errorf("status should be `%d`, got `%d` instead", http.StatusBadRequest, status)
	}
}

func TestClient_File(t *testing.T) {
	c := client()
	invalidFile := 20
	fileResponse := &FileResponse{
		Success: true,
		File: &File{
			ID:         19,
			Filename:   "image.jpg",
			Type:       "image/jpeg",
			CreatedAt:  time.Now().String(),
			Size:       10000,
			Attachment: nil,
		},
	}
	respData, errr := json.Marshal(fileResponse)
	if errr != nil {
		t.Errorf("%v", errr.Error())
	}

	defer gock.Off()

	gock.New(crmURL).
		Get(fmt.Sprintf("/files/%d", fileResponse.File.ID)).
		Reply(200).
		BodyString(string(respData))

	gock.New(crmURL).
		Get(fmt.Sprintf("/files/%d", invalidFile)).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Not Found"}`)

	s, status, err := c.File(fileResponse.File.ID)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if s.Success != true {
		t.Errorf("%v", err)
	}

	if s.File.ID != fileResponse.File.ID {
		t.Error("invalid response data")
	}

	s, status, err = c.File(invalidFile)
	if err == nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusNotFound {
		t.Errorf("status should be `%d`, got `%d` instead", http.StatusNotFound, status)
	}
}

func TestClient_FileDelete(t *testing.T) {
	c := client()
	successful := 19
	badRequest := 20
	notFound := 21

	defer gock.Off()

	gock.New(crmURL).
		Post(fmt.Sprintf("/files/%d/delete", successful)).
		Reply(200).
		BodyString(`{"success": true}`)

	gock.New(crmURL).
		Post(fmt.Sprintf("/files/%d/delete", badRequest)).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Error"}`)

	gock.New(crmURL).
		Post(fmt.Sprintf("/files/%d/delete", notFound)).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Not Found"}`)

	data, status, err := c.FileDelete(successful)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	data, _, err = c.FileDelete(badRequest)
	if err == nil {
		t.Errorf("%v", err)
	}

	data, _, err = c.FileDelete(notFound)
	if err == nil {
		t.Errorf("%v", err)
	}
}

func TestClient_FileDownload(t *testing.T) {
	c := client()
	successful := 19
	fail := 20
	fileData := "file data"

	defer gock.Off()

	gock.New(crmURL).
		Get(fmt.Sprintf("/files/%d/download", successful)).
		Reply(200).
		BodyString(fileData)

	gock.New(crmURL).
		Get(fmt.Sprintf("/files/%d/download", fail)).
		Reply(400).
		BodyString("")

	data, status, err := c.FileDownload(successful)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	fetchedByte, err := ioutil.ReadAll(data)
	if err != nil {
		t.Error(err)
	}

	fetched := string(fetchedByte)
	if fetched != fileData {
		t.Error("file data mismatch")
	}

	data, status, err = c.FileDownload(fail)
	if err == nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusBadRequest {
		t.Errorf("status should be `%d`, got `%d` instead", http.StatusBadRequest, status)
	}
}

func TestClient_FileEdit(t *testing.T) {
	c := client()
	successful := 19
	fail := 20
	resp := FileResponse{
		Success: true,
		File:    &File{Filename: "image.jpg"},
	}
	respData, _ := json.Marshal(resp)

	defer gock.Off()

	gock.New(crmURL).
		Post(fmt.Sprintf("/files/%d/edit", successful)).
		Reply(200).
		BodyString(string(respData))

	gock.New(crmURL).
		Post(fmt.Sprintf("/files/%d/edit", fail)).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Not Found"}`)

	data, status, err := c.FileEdit(successful, *resp.File)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	if data.File.Filename != resp.File.Filename {
		t.Errorf("filename should be `%s`, got `%s` instead", resp.File.Filename, data.File.Filename)
	}

	data, _, err = c.FileEdit(fail, *resp.File)
	if err == nil {
		t.Errorf("%v", err)
	}
}

func TestClient_CustomFields(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/custom-fields").
		AddMatcher(func(r *http.Request, _ *gock.Request) (bool, error) {
			typeValues, ok := r.URL.Query()["filter[type][]"]
			if !ok || len(typeValues) != 2 {
				return false, nil
			}
			return typeValues[0] == "string" && typeValues[1] == "text", nil
		}).
		Reply(200).
		BodyString(`{"success": true}`)

	data, status, err := c.CustomFields(CustomFieldsRequest{
		Filter: CustomFieldsFilter{
			Type: []string{"string", "text"},
		},
	})

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CustomFields_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	gock.New(crmURL).
		Get("/custom-fields").
		MatchParam("filter[type][]", codeFail).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	data, _, err := c.CustomFields(CustomFieldsRequest{Filter: CustomFieldsFilter{Type: []string{codeFail}}})
	if err == nil {
		t.Errorf("%v", err)
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_CustomDictionariesCreate(t *testing.T) {
	c := client()

	code := "test_" + RandomString(8)

	defer gock.Off()

	customDictionary := CustomDictionary{
		Name: "test2",
		Code: code,
		Elements: []Element{
			{
				Name: "test",
				Code: "test",
			},
		},
	}

	j, _ := json.Marshal(&customDictionary)

	p := url.Values{
		"customDictionary": {string(j)},
	}

	gock.New(crmURL).
		Post("/custom-fields/dictionaries/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true, "id": 1}`)

	data, status, err := c.CustomDictionariesCreate(customDictionary)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if data.Success != true {
		t.Errorf("%v", err)
	}

	gock.New(crmURL).
		Get("/custom-fields/dictionaries").
		MatchParam("filter[name]", "test").
		MatchParam("limit", "10").
		MatchParam("page", "1").
		Reply(200).
		BodyString(`{"success": true}`)

	cds, status, err := c.CustomDictionaries(CustomDictionariesRequest{
		Filter: CustomDictionariesFilter{
			Name: "test",
		},
		Limit: 10,
		Page:  1,
	})

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {

		t.Errorf("%v", err)
	}

	if cds.Success != true {
		t.Errorf("%v", err)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/custom-fields/dictionaries/%s", code)).
		Reply(200).
		BodyString(`{"success": true}`)

	cd, status, err := c.CustomDictionary(code)

	if err != nil {
		t.Errorf("%v", err)
	}

	if cd.Success != true {
		t.Errorf("%v", err)
	}

	customDictionary.Name = "test223"
	customDictionary.Elements = []Element{
		{
			Name: "test3",
			Code: "test3",
		},
	}

	j, _ = json.Marshal(&customDictionary)

	p = url.Values{
		"customDictionary": {string(j)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/custom-fields/dictionaries/%s/edit", customDictionary.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	cde, status, err := c.CustomDictionaryEdit(customDictionary)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if cde.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CustomDictionariesCreate_Fail(t *testing.T) {
	c := client()

	defer gock.Off()

	customDictionary := CustomDictionary{
		Name: "test2",
		Code: RandomString(8),
		Elements: []Element{
			{
				Name: "test",
				Code: "test",
			},
		},
	}

	j, _ := json.Marshal(&customDictionary)

	p := url.Values{
		"customDictionary": {string(j)},
	}

	gock.New(crmURL).
		Post("/custom-fields/dictionaries/create").
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	data, _, err := c.CustomDictionariesCreate(customDictionary)
	if err == nil {
		t.Errorf("%v", err)
	}

	if data.Success != false {
		t.Error(successFail)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/custom-fields/dictionaries/%s", codeFail)).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Not found"}`)

	cd, status, err := c.CustomDictionary(codeFail)
	if err == nil {
		t.Errorf("%v", err)
	}

	if cd.Success != false {
		t.Error(successFail)
	}

	customDictionary.Name = "test223"
	customDictionary.Elements = []Element{
		{
			Name: "test3",
		},
	}

	j, _ = json.Marshal(&customDictionary)

	p = url.Values{
		"customDictionary": {string(j)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/custom-fields/dictionaries/%s/edit", customDictionary.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	cde, status, err := c.CustomDictionaryEdit(customDictionary)
	if err == nil {
		t.Errorf("%v", err)
	}

	if status < http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if cde.Success != false {
		t.Error(successFail)
	}
}

func TestClient_CustomFieldsCreate(t *testing.T) {
	c := client()
	codeCustomField := RandomString(8)

	defer gock.Off()

	customFields := CustomFields{
		Name:        codeCustomField,
		Code:        codeCustomField,
		Type:        "text",
		Entity:      "order",
		DisplayArea: "customer",
	}

	j, _ := json.Marshal(&customFields)

	p := url.Values{
		"customField": {string(j)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/custom-fields/%s/create", customFields.Entity)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(201).
		BodyString(`{"success": true, "id": 1}`)

	data, status, err := c.CustomFieldsCreate(customFields)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if data.Success != true {

		t.Errorf("%v", err)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/custom-fields/%s/%s", "order", codeCustomField)).
		Reply(200).
		BodyString(`{"success": true}`)

	customField, status, err := c.CustomField("order", codeCustomField)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if customField.Success != true {
		t.Errorf("%v", err)
	}

	customFields.DisplayArea = "delivery"

	j, _ = json.Marshal(&customFields)

	p = url.Values{
		"customField": {string(j)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/custom-fields/%s/%s/edit", customFields.Entity, customFields.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(200).
		BodyString(`{"success": true}`)

	customFieldEdit, status, err := c.CustomFieldEdit(customFields)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if customFieldEdit.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CustomFieldsCreate_Fail(t *testing.T) {
	c := client()

	codeCustomField := "test_" + RandomString(8)

	defer gock.Off()

	customFields := CustomFields{
		Name:        codeCustomField,
		Type:        "text",
		Entity:      "order",
		DisplayArea: "customer",
	}

	j, _ := json.Marshal(&customFields)

	p := url.Values{
		"customField": {string(j)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/custom-fields/%s/create", customFields.Entity)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Errors in the input parameters"}`)

	data, _, err := c.CustomFieldsCreate(customFields)
	if err == nil {
		t.Errorf("%v", err)
	}

	if data.Success != false {
		t.Error(successFail)
	}

	gock.New(crmURL).
		Get(fmt.Sprintf("/custom-fields/%s/%s", "order", codeCustomField)).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "Not found"}`)

	customField, status, err := c.CustomField("order", codeCustomField)
	if err == nil {
		t.Errorf("%v", err)
	}

	if status < http.StatusBadRequest {
		t.Error(statusFail)
	}

	if customField.Success != false {
		t.Error(successFail)
	}

	customFields.DisplayArea = "delivery"

	j, _ = json.Marshal(&customFields)

	p = url.Values{
		"customField": {string(j)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/custom-fields/%s/%s/edit", customFields.Entity, customFields.Code)).
		MatchType("url").
		BodyString(p.Encode()).
		Reply(404).
		BodyString(`{"success": false, "errorMsg": "API method not found"}`)

	customFieldEdit, status, err := c.CustomFieldEdit(customFields)
	if err == nil {
		t.Errorf("%v", err)
	}

	if customFieldEdit.Success != false {
		t.Error(successFail)
	}
}

func TestClient_UpdateScopes(t *testing.T) {
	c := client()

	code := RandomString(8)

	defer gock.Off()

	request := ScopesRequired{Scopes: []string{"scope1", "scope2"}}

	jr, _ := json.Marshal(&request)

	gock.New(crmURL).
		Post(fmt.Sprintf("/integration-modules/%s/update-scopes", code)).
		BodyString((url.Values{
			"requires": {string(jr)},
		}).Encode()).
		Reply(200).
		BodyString(`{"success": true, "apiKey": "newApiKey"}`)

	m, status, err := c.UpdateScopes(code, request)
	if err != nil {
		t.Errorf("%v", err)
	}

	if status != http.StatusOK {
		t.Errorf("%v", err)
	}

	if m.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_UpdateScopes_Fail(t *testing.T) {
	c := client()

	code := RandomString(8)

	defer gock.Off()

	request := ScopesRequired{Scopes: []string{"scope1", "scope2"}}

	jr, _ := json.Marshal(&request)

	gock.New(crmURL).
		Post(fmt.Sprintf("/integration-modules/%s/update-scopes", code)).
		BodyString((url.Values{
			"requires": {string(jr)},
		}).Encode()).
		Reply(400).
		BodyString(`{"success": false, "errorMsg": "Not enabled simple connection"}`)

	m, status, err := c.UpdateScopes(code, request)
	if err == nil {
		t.Error("Error must be return")
	}

	if status != http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if m.Success != false {
		t.Error(successFail)
	}
}

func TestClient_BonusOperations(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/v5/loyalty/bonus/operations").
		MatchParam("filter[loyalties][]", "1").
		MatchParam("filter[loyalties][]", "3").
		MatchParam("cursor", "qwe").
		MatchParam("limit", "3").
		Reply(200).
		BodyString(`{"success": true}`)

	c := client()

	data, status, err := c.BonusOperations(BonusOperationsRequest{
		Filter: BonusOperationsFilter{
			Loyalties: []int{1, 3},
		},
		Cursor: "qwe",
		Limit:  3,
	})

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Logf("%v", err)
	}

	if data.Success != true {
		t.Logf("%v", err)
	}
}

func TestClient_BonusOperations_Fail(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/v5/loyalty/bonus/operations").
		MatchParam("filter[loyalties][]", "1").
		MatchParam("filter[loyalties][]", "3").
		MatchParam("cursor", "qwe").
		MatchParam("limit", "3").
		Reply(400).
		BodyString(`{"success": false,"errorMsg": "Internal Server Error"}`)

	c := client()

	data, _, err := c.BonusOperations(BonusOperationsRequest{
		Filter: BonusOperationsFilter{
			Loyalties: []int{1, 3},
		},
		Cursor: "qwe",
		Limit:  3,
	})

	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_AccountBonusOperations(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/v5/loyalty/account/123/bonus/operations").
		MatchParam("filter[createdAtFrom]", "2012-12-12").
		MatchParam("filter[createdAtTo]", "2012-12-13").
		MatchParam("page", "3").
		MatchParam("limit", "10").
		Reply(200).
		BodyString(`{"success": true}`)

	c := client()

	data, status, err := c.AccountBonusOperations(123, AccountBonusOperationsRequest{
		Filter: AccountBonusOperationsFilter{
			CreatedAtFrom: "2012-12-12",
			CreatedAtTo:   "2012-12-13",
		},
		Page:  3,
		Limit: 10,
	})

	if err != nil {
		t.Errorf("%v", err)
	}

	if status >= http.StatusBadRequest {
		t.Logf("%v", err)
	}

	if data.Success != true {
		t.Logf("%v", err)
	}
}

func TestClient_AccountBonusOperations_Fail(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get("/api/v5/loyalty/account/123/bonus/operations").
		MatchParam("filter[createdAtFrom]", "2012-12-12").
		MatchParam("filter[createdAtTo]", "2012-12-13").
		MatchParam("page", "3").
		MatchParam("limit", "10").
		Reply(400).
		BodyString(`{"success": false,"errorMsg": "Internal Server Error"}`)

	c := client()

	data, _, err := c.AccountBonusOperations(123, AccountBonusOperationsRequest{
		Filter: AccountBonusOperationsFilter{
			CreatedAtFrom: "2012-12-12",
			CreatedAtTo:   "2012-12-13",
		},
		Page:  3,
		Limit: 10,
	})

	if err == nil {
		t.Error("Error must be return")
	}

	if data.Success != false {
		t.Error(successFail)
	}
}

func TestClient_ProductsBatchCreate(t *testing.T) {
	defer gock.Off()

	products := getProductsCreate()
	productsJSON, err := json.Marshal(products)
	assert.NoError(t, err)

	p := url.Values{"products": {string(productsJSON)}}

	gock.New(crmURL).
		Post(prefix + "/store/products/batch/create").
		BodyString(p.Encode()).
		Reply(http.StatusOK).
		JSON(getProductsCreateResponse())

	resp, status, err := client().ProductsBatchCreate(products)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if resp.Success != true || resp.ProcessedProductsCount == 0 {
		t.Errorf("%v", err)
	}
}

func TestClient_ProductsBatchCreateFail(t *testing.T) {
	defer gock.Off()

	products := getProductsCreate()
	productsJSON, err := json.Marshal(products)
	assert.NoError(t, err)

	p := url.Values{"products": {string(productsJSON)}}

	gock.New(crmURL).
		Post(prefix + "/store/products/batch/create").
		BodyString(p.Encode()).
		Reply(http.StatusBadRequest).
		JSON(`{"success":false,"errorMsg":"Something went wrong"}`)

	resp, status, err := client().ProductsBatchCreate(products)

	if err == nil {
		t.Error("Expected error")
	}

	if status < http.StatusBadRequest {
		t.Errorf("%v", err)
	}

	if resp.Success != false {
		t.Error(successFail)
	}
}

func TestClient_ProductsBatchEdit(t *testing.T) {
	defer gock.Off()

	products := getProductsEdit()
	productsJSON, err := json.Marshal(products)
	assert.NoError(t, err)

	p := url.Values{"products": {string(productsJSON)}}

	gock.New(crmURL).
		Post(prefix + "/store/products/batch/edit").
		BodyString(p.Encode()).
		Reply(http.StatusOK).
		JSON(getProductsEditResponse())

	resp, status, err := client().ProductsBatchEdit(products)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if resp.Success != true || resp.ProcessedProductsCount == 0 {
		t.Errorf("%v", err)
	}
}

func TestClient_ProductsBatchEditFail(t *testing.T) {
	defer gock.Off()

	products := getProductsEdit()
	productsJSON, err := json.Marshal(products)
	assert.NoError(t, err)

	p := url.Values{"products": {string(productsJSON)}}

	gock.New(crmURL).
		Post(prefix + "/store/products/batch/edit").
		BodyString(p.Encode()).
		Reply(http.StatusInternalServerError).
		JSON(`{"success":false,"errorMsg":"Something went wrong"}`)

	resp, status, err := client().ProductsBatchEdit(products)

	if err == nil {
		t.Error("Expected error")
	}

	if status != http.StatusInternalServerError {
		t.Errorf("%v", err)
	}

	if resp.Success != false {
		t.Error(successFail)
	}
}

func TestClient_LoyaltyAccountCreate(t *testing.T) {
	defer gock.Off()

	acc := getLoyaltyAccountCreate()
	accJSON, _ := json.Marshal(acc)
	p := url.Values{
		"site":           {"second"},
		"loyaltyAccount": {string(accJSON)},
	}

	gock.New(crmURL).
		Post(prefix + "/loyalty/account/create").
		BodyString(p.Encode()).
		Reply(http.StatusOK).
		JSON(getLoyaltyAccountCreateResponse())

	resp, status, err := client().LoyaltyAccountCreate("second", acc)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if resp.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_LoyaltyAccountCreateFail(t *testing.T) {
	defer gock.Off()

	acc := getLoyaltyAccountCreate()
	accJSON, _ := json.Marshal(acc)
	p := url.Values{
		"site":           {"second"},
		"loyaltyAccount": {string(accJSON)},
	}

	gock.New(crmURL).
		Post("/loyalty/account/create").
		BodyString(p.Encode()).
		Reply(http.StatusInternalServerError).
		JSON(`{"success":false,"errorMsg":"Something went wrong"}`)

	resp, status, err := client().LoyaltyAccountCreate("second", acc)

	if err == nil {
		t.Error("Expected error")
	}

	if status != http.StatusInternalServerError {
		t.Errorf("%v", err)
	}

	if resp.Success != false {
		t.Error(successFail)
	}
}

func TestClient_LoyaltyAccountEdit(t *testing.T) {
	defer gock.Off()

	acc := getLoyaltyAccountCreate()
	acc.PhoneNumber = "89142221020"
	req := SerializedEditLoyaltyAccount{acc.SerializedBaseLoyaltyAccount}
	reqJSON, _ := json.Marshal(req)
	p := url.Values{
		"loyaltyAccount": {string(reqJSON)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/loyalty/account/%d/edit", 13)).
		BodyString(p.Encode()).
		Reply(http.StatusOK).
		JSON(getLoyaltyAccountEditResponse())

	res, status, err := client().LoyaltyAccountEdit(13, req)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_LoyaltyAccountEditFail(t *testing.T) {
	defer gock.Off()

	acc := getLoyaltyAccountCreate()
	acc.PhoneNumber = "89142221020"
	req := SerializedEditLoyaltyAccount{acc.SerializedBaseLoyaltyAccount}
	reqJSON, _ := json.Marshal(req)
	p := url.Values{
		"loyaltyAccount": {string(reqJSON)},
	}

	gock.New(crmURL).
		Post(fmt.Sprintf("/loyalty/account/%d/edit", 13)).
		BodyString(p.Encode()).
		Reply(http.StatusInternalServerError).
		JSON(`{"success":false,"errorMsg":"Something went wrong"}`)

	res, status, err := client().LoyaltyAccountEdit(13, req)

	if err == nil {
		t.Error("Expected error")
	}

	if status != http.StatusInternalServerError {
		t.Errorf("%v", err)
	}

	if res.Success != false {
		t.Error(successFail)
	}
}

func TestClient_LoyaltyAccount(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get(prefix + fmt.Sprintf("/loyalty/account/%d", 13)).
		Reply(http.StatusOK).
		JSON(getLoyaltyAccountResponse())

	res, status, err := client().LoyaltyAccount(13)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}

	assert.NotEmpty(t, res.LoyaltyAccount.ID)
	assert.NotEmpty(t, res.LoyaltyAccount.Loyalty)
	assert.NotEmpty(t, res.LoyaltyAccount.Customer)
	assert.NotEmpty(t, res.LoyaltyAccount.PhoneNumber)
	assert.NotEmpty(t, res.LoyaltyAccount.NextLevelSum)
	assert.NotEmpty(t, res.LoyaltyAccount.LoyaltyLevel)
	assert.NotEmpty(t, res.LoyaltyAccount.CreatedAt)
	assert.NotEmpty(t, res.LoyaltyAccount.ActivatedAt)
	assert.NotEmpty(t, res.LoyaltyAccount.Status)
}

func TestClient_LoyaltyAccountActivate(t *testing.T) {
	defer gock.Off()

	var resp LoyaltyAccountActivateResponse
	err := json.Unmarshal([]byte(getLoyaltyAccountResponse()), &resp)
	assert.NoError(t, err)
	resp.Verification = SmsVerification{
		CreatedAt:  "2022-11-24 12:39:37",
		ExpiredAt:  "2022-11-24 12:39:37",
		VerifiedAt: "2022-11-24 13:39:37",
		CheckID:    "test",
		ActionType: "test",
	}
	gock.New(crmURL).
		Post(prefix + fmt.Sprintf("/loyalty/account/%d/activate", 13)).
		Body(strings.NewReader("")).
		Reply(http.StatusOK).
		JSON(resp)

	res, status, err := client().LoyaltyAccountActivate(13)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}

	assert.NotEmpty(t, res.LoyaltyAccount.ID)
	assert.NotEmpty(t, res.LoyaltyAccount.Loyalty)
	assert.NotEmpty(t, res.LoyaltyAccount.Customer)
	assert.NotEmpty(t, res.LoyaltyAccount.PhoneNumber)
	assert.NotEmpty(t, res.LoyaltyAccount.NextLevelSum)
	assert.NotEmpty(t, res.LoyaltyAccount.LoyaltyLevel)
	assert.NotEmpty(t, res.LoyaltyAccount.CreatedAt)
	assert.NotEmpty(t, res.LoyaltyAccount.ActivatedAt)
	assert.NotEmpty(t, res.LoyaltyAccount.Status)
	assert.NotEmpty(t, res.Verification)
}

func TestClient_LoyaltyBonusCredit(t *testing.T) {
	defer gock.Off()

	req := LoyaltyBonusCreditRequest{
		Amount:      120,
		ExpiredDate: "2023-11-24 12:39:37",
		Comment:     "Test",
	}
	body, err := query.Values(req)
	assert.NoError(t, err)

	gock.New(crmURL).
		Post(prefix + fmt.Sprintf("/loyalty/account/%d/bonus/credit", 13)).
		BodyString(body.Encode()).
		Reply(http.StatusOK).
		JSON(`{
			"success":true,
			"loyaltyBonus": {
				"amount":120,
				"expiredDate":"2023-11-24 12:39:37"
			}
		}`)

	res, status, err := client().LoyaltyBonusCredit(13, req)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_LoyaltyBonusCreditFail(t *testing.T) {
	defer gock.Off()

	req := LoyaltyBonusCreditRequest{
		Amount:      120,
		ExpiredDate: "2023-11-24 12:39:37",
		Comment:     "Test",
	}
	body, err := query.Values(req)
	assert.NoError(t, err)

	gock.New(crmURL).
		Post(prefix + fmt.Sprintf("/loyalty/account/%d/bonus/credit", 13)).
		BodyString(body.Encode()).
		Reply(http.StatusInternalServerError).
		JSON(`{"success":false,"errorMsg":"Something went wrong"}`)

	res, status, err := client().LoyaltyBonusCredit(13, req)

	if err == nil {
		t.Error("Expected error")
	}

	if status != http.StatusInternalServerError {
		t.Errorf("%v", err)
	}

	if res.Success != false {
		t.Error(successFail)
	}
}

func TestClient_LoyaltyBonusStatusDetails(t *testing.T) {
	defer gock.Off()

	req := LoyaltyBonusStatusDetailsRequest{
		Limit: 20,
		Page:  3,
	}

	gock.New(crmURL).
		Get(prefix+fmt.Sprintf("/loyalty/account/%d/bonus/%s/details", 13, "waiting_activation")).
		MatchParam("limit", strconv.Itoa(20)).
		MatchParam("page", strconv.Itoa(3)).
		Reply(http.StatusOK).
		JSON(getBonusDetailsResponse())

	res, status, err := client().LoyaltyBonusStatusDetails(13, "waiting_activation", req)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}

	assert.NotEmpty(t, res.Pagination.TotalCount)
	assert.NotEmpty(t, res.Bonuses)
	assert.NotEmpty(t, res.Statistic.TotalAmount)
}

func TestClient_LoyaltyAccounts(t *testing.T) {
	defer gock.Off()

	req := LoyaltyAccountsRequest{
		Filter: LoyaltyAccountAPIFilter{
			Status:      "activated",
			PhoneNumber: "89185556363",
			Ids:         []int{14},
			Level:       5,
			Loyalties:   []int{2},
			CustomerID:  "109",
		},
	}

	gock.New(crmURL).
		Get(prefix + "/loyalty/accounts").
		MatchParams(map[string]string{
			"filter[phoneNumber]": "89185556363",
			"filter[status]":      "activated",
			"filter[level]":       "5",
			"filter[customerId]":  "109",
		}).
		Reply(http.StatusOK).
		JSON(getLoyaltyAccountsResponse())

	res, status, err := client().LoyaltyAccounts(req)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}

	assert.Equal(t, req.Filter.Ids[0], res.LoyaltyAccounts[0].ID)
	assert.Equal(t, req.Filter.Loyalties[0], res.LoyaltyAccounts[0].Loyalty.ID)
	assert.True(t, res.LoyaltyAccounts[0].Active)
	assert.Equal(t, req.Filter.PhoneNumber, res.LoyaltyAccounts[0].PhoneNumber)
	assert.Equal(t, req.Filter.Status, res.LoyaltyAccounts[0].Status)
}

func TestClient_LoyaltyCalculate(t *testing.T) {
	defer gock.Off()

	req := getLoyaltyCalculateReq()
	orderJSON, err := json.Marshal(req.Order)
	assert.NoError(t, err)

	p := url.Values{
		"site":    {req.Site},
		"bonuses": {fmt.Sprintf("%f", req.Bonuses)},
		"order":   {string(orderJSON)},
	}

	gock.New(crmURL).
		Post(prefix + "/loyalty/calculate").
		BodyString(p.Encode()).
		Reply(http.StatusOK).
		JSON(getLoyaltyCalculateResponse())

	res, status, err := client().LoyaltyCalculate(req)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}

	assert.Equal(t, float32(999), res.Order.BonusesCreditTotal)
	assert.Equal(t, float32(10), res.Order.BonusesChargeTotal)
	assert.Equal(t, req.Order.PrivilegeType, res.Order.PrivilegeType)
	assert.Equal(t, float64(9990), res.Order.TotalSumm)
	assert.Equal(t, 13, res.Order.LoyaltyAccount.ID)
	assert.Equal(t, float64(240), res.Order.LoyaltyAccount.Amount)
	assert.Equal(t, req.Order.Customer.ID, res.Order.Customer.ID)

	assert.Equal(t, float32(999), res.Order.Items[0].BonusesCreditTotal)
	assert.Equal(t, float32(10), res.Order.Items[0].BonusesChargeTotal)
	assert.Equal(t, req.Order.Items[0].PriceType.Code, res.Order.Items[0].PriceType.Code)
	assert.Equal(t, req.Order.Items[0].InitialPrice, res.Order.Items[0].InitialPrice)
	assert.Equal(t, "bonus_charge", res.Order.Items[0].Discounts[0].Type)
	assert.Equal(t, float32(10), res.Order.Items[0].Discounts[0].Amount)
	assert.Equal(t, float64(9990), res.Order.Items[0].Prices[0].Price)
	assert.Equal(t, float32(1), res.Order.Items[0].Prices[0].Quantity)
	assert.Equal(t, float32(1), res.Order.Items[0].Quantity)
	assert.Equal(t, "696999ed-bc8d-4d0f-9627-527acf7b1d57", res.Order.Items[0].Offer.XMLID)

	assert.Equal(t, req.Order.PrivilegeType, res.Calculations[0].PrivilegeType)
	assert.Equal(t, req.Bonuses, res.Calculations[0].Discount)
	assert.Equal(t, float32(999), res.Calculations[0].CreditBonuses)
	assert.Equal(t, float32(240), res.Calculations[0].MaxChargeBonuses)

	assert.Equal(t, float32(240), res.Calculations[0].MaxChargeBonuses)
	assert.Equal(t, "Бонусная программа", res.Loyalty.Name)
	assert.Equal(t, float32(1), res.Loyalty.ChargeRate)
}

func TestClient_OrderLoyaltyApply(t *testing.T) {
	defer gock.Off()

	applyRound := true
	req := OrderLoyaltyApplyRequest{
		Site:    "main",
		Order:   Order{ID: 7751, ApplyRound: &applyRound},
		Bonuses: 10,
	}
	orderJSON, err := json.Marshal(req.Order)
	assert.NoError(t, err)

	p := url.Values{
		"site":    {req.Site},
		"bonuses": {fmt.Sprintf("%f", req.Bonuses)},
		"order":   {string(orderJSON)},
	}

	gock.New(crmURL).
		Post(prefix + "/orders/loyalty/apply").
		BodyString(p.Encode()).
		Reply(http.StatusOK).
		JSON(`{"success":true,"verification":{"checkId":"check-id","actionType":"bonus_charge"}}`)

	res, status, err := client().OrderLoyaltyApply(req)

	assert.NoError(t, err)
	assert.True(t, statuses[status])
	assert.True(t, res.Success)
	assert.Equal(t, "check-id", res.Verification.CheckID)
}

func TestClient_OrderLoyaltyCancelBonusOperations(t *testing.T) {
	defer gock.Off()

	applyRound := true
	req := OrderLoyaltyCancelBonusOperationsRequest{
		Site:  "main",
		Order: Order{ID: 7751, ApplyRound: &applyRound},
	}
	orderJSON, err := json.Marshal(req.Order)
	assert.NoError(t, err)

	p := url.Values{
		"site":  {req.Site},
		"order": {string(orderJSON)},
	}

	gock.New(crmURL).
		Post(prefix + "/orders/loyalty/cancel-bonus-operations").
		BodyString(p.Encode()).
		Reply(http.StatusOK).
		JSON(`{"success":true,"order":{"id":7751,"bonusesChargeTotal":0}}`)

	res, status, err := client().OrderLoyaltyCancelBonusOperations(req)

	assert.NoError(t, err)
	assert.True(t, statuses[status])
	assert.True(t, res.Success)
	require.NotNil(t, res.Order)
	assert.Equal(t, 7751, res.Order.ID)
}

func TestClient_LoyaltyAccountsDecodesStringLastCheckID(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get(prefix + "/loyalty/accounts").
		Reply(http.StatusOK).
		JSON(`{"success":true,"pagination":{"totalPageCount":1},"loyaltyAccounts":[{"id":14,"lastCheckId":"check-id"}]}`)

	res, _, err := client().LoyaltyAccounts(LoyaltyAccountsRequest{})

	assert.NoError(t, err)
	require.Len(t, res.LoyaltyAccounts, 1)
	assert.Equal(t, "check-id", res.LoyaltyAccounts[0].LastCheckID)
}

func TestClient_GetLoyalties(t *testing.T) {
	defer gock.Off()

	active := new(int)
	*active = 1

	req := LoyaltiesRequest{
		Filter: LoyaltyAPIFilter{
			Active: active,
			Ids:    []int{2},
			Sites:  []string{"main"},
		},
	}

	gock.New(crmURL).
		Get(prefix + "/loyalty/loyalties").
		MatchParams(map[string]string{
			"filter[active]":  "1",
			"filter[sites][]": "main",
			"filter[ids][]":   "2",
		}).
		Reply(http.StatusOK).
		JSON(getLoyaltiesResponse())

	res, status, err := client().GetLoyalties(req)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}

	assert.NotEmpty(t, res.Pagination)
	assert.True(t, res.Loyalties[0].Active)
	assert.False(t, res.Loyalties[0].Blocked)
	assert.Equal(t, 2, res.Loyalties[0].ID)
	assert.Equal(t, "Бонусная программа", res.Loyalties[0].Name)
	assert.False(t, res.Loyalties[0].ConfirmSmsCharge)
	assert.False(t, res.Loyalties[0].ConfirmSmsCharge)
	assert.NotEmpty(t, res.Loyalties[0].CreatedAt)
	assert.NotEmpty(t, res.Loyalties[0].ActivatedAt)
}

func TestClient_GetLoyaltyById(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get(prefix + "/loyalty/loyalties/2").
		Reply(http.StatusOK).
		JSON(getLoyaltyResponse())

	res, status, err := client().GetLoyaltyByID(2)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}

	assert.True(t, res.Loyalty.Active)
	assert.False(t, res.Loyalty.Blocked)
	assert.Equal(t, 2, res.Loyalty.ID)
	assert.Equal(t, 4, len(res.Loyalty.LoyaltyLevels))
	assert.Equal(t, "Бонусная программа", res.Loyalty.Name)
	assert.False(t, res.Loyalty.ConfirmSmsCharge)
	assert.False(t, res.Loyalty.ConfirmSmsCharge)
	assert.NotEmpty(t, res.Loyalty.CreatedAt)
	assert.NotEmpty(t, res.Loyalty.ActivatedAt)
}

func TestClient_OrderIntegrationDeliveryCancel(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Post(prefix + "/orders/123/delivery/cancel").
		MatchParams(map[string]string{
			"by":    "id",
			"force": "true",
		}).
		Reply(http.StatusOK).
		JSON(`{"success":true}`)

	res, status, err := client().OrderIntegrationDeliveryCancel("id", true, "123")

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}
}

func TestClient_CreateProductsGroup(t *testing.T) {
	defer gock.Off()

	group := ProductGroup{
		ParentID:    19,
		Name:        "Подкатегория хлама",
		Site:        "main",
		Active:      true,
		Description: "Ну и хлам!",
		ExternalID:  "ti22",
	}

	body, err := json.Marshal(group)
	assert.NoError(t, err)

	p := url.Values{
		"productGroup": {string(body)},
	}

	gock.New(crmURL).
		Post(prefix + "/store/product-groups/create").
		BodyString(p.Encode()).
		Reply(http.StatusCreated).
		JSON(`{"success":true,"id":32}`)

	res, status, err := client().CreateProductsGroup(group)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}

	assert.Equal(t, 32, res.ID)
}

func TestClient_EditProductsGroup(t *testing.T) {
	defer gock.Off()

	group := ProductGroup{
		Name:       "Ценнейший хлам из хламов",
		Active:     true,
		ExternalID: "ti22",
	}

	body, err := json.Marshal(group)
	assert.NoError(t, err)

	p := url.Values{
		"by":           {"id"},
		"site":         {"main"},
		"productGroup": {string(body)},
	}

	gock.New(crmURL).
		Post(prefix + "/store/product-groups/32/edit").
		BodyString(p.Encode()).
		Reply(http.StatusOK).
		JSON(`{"success":true,"id":32}`)

	res, status, err := client().EditProductsGroup("id", "32", "main", group)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if res.Success != true {
		t.Errorf("%v", err)
	}

	assert.Equal(t, 32, res.ID)
}

func TestClient_GetOrderPlate(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get(prefix + "/orders/124/plates/1/print").
		MatchParams(map[string]string{
			"by":   "id",
			"site": "main",
		}).
		Reply(200).
		Body(ioutil.NopCloser(strings.NewReader("PDF")))

	data, status, err := client().GetOrderPlate("id", "124", "main", 1)

	if err != nil {
		t.Errorf("%v", err)
	}

	assert.NotNil(t, data)
	assert.Equal(t, status, http.StatusOK)
}

func TestClient_GetOrderPlateFail(t *testing.T) {
	defer gock.Off()

	gock.New(crmURL).
		Get(prefix + "/orders/124/plates/1/print").
		MatchParams(map[string]string{
			"by":   "id",
			"site": "main",
		}).
		Reply(404).
		JSON(`{
			"success": false,
			"errorMsg": "Not found"
		}`)

	data, status, err := client().GetOrderPlate("id", "124", "main", 1)

	if err == nil {
		t.Error("Expected error")
	}

	assert.Nil(t, data)
	assert.Equal(t, status, http.StatusNotFound)
	assert.Equal(t, "Not found", err.(APIError).Error()) //nolint:errorlint
}

func TestClient_NotificationsSend(t *testing.T) {
	defer gock.Off()
	req := NotificationsSendRequest{
		UserGroups: []UserGroupType{UserGroupSuperadmins},
		Type:       NotificationTypeInfo,
		Message:    "Hello everyone!",
	}
	data, err := json.Marshal(req)
	if err != nil {
		t.Error(err)
	}

	gock.New(crmURL).
		Post(prefix + "/notifications/send").
		BodyString(url.Values{"notification": {string(data)}}.Encode()).
		Reply(http.StatusOK).
		JSON(`{"success":true}`)

	status, err := client().NotificationsSend(req)

	assert.NoError(t, err)
	assert.True(t, statuses[status])
}

func TestClient_ListMGChannelTemplates(t *testing.T) {
	defer gock.Off()
	gock.New(crmURL).
		Get("/reference/mg-channels/templates").
		MatchParams(map[string]string{
			"limit":      "10",
			"page":       "5",
			"channel_id": "1",
		}).
		Reply(http.StatusOK).
		JSON(getMGTemplatesResponse())

	resp, code, err := client().ListMGChannelTemplates(1, 5, 10)

	assert.NoError(t, err)
	assert.True(t, statuses[code])
	assert.NotEmpty(t, resp.Pagination)
	assert.NotEmpty(t, resp.Templates)

	template := resp.Templates[0]
	assert.Equal(t, 1, template.ID)
	assert.Equal(t, 1, template.Channel.ID)
	assert.Equal(t, 1, template.Channel.ExternalID)
	assert.Equal(t, "NAMEAAA", template.Name)

	assert.Equal(t, TemplateItemTypeText, template.BodyTemplate[0].Type)
	assert.Equal(t, "Text_0", template.BodyTemplate[0].Text)

	assert.Equal(t, TemplateItemTypeVar, template.BodyTemplate[1].Type)
	assert.Equal(t, TemplateVarCustom, template.BodyTemplate[1].VarType)
	assert.Equal(t, []string{"Text_1"}, template.BodyTemplateExample)
	assert.Equal(t, "en", template.Lang)
	assert.Equal(t, "test_0", template.Category)

	assert.Equal(t, TemplateItemTypeText, template.Header.Text.Parts[0].Type)
	assert.Equal(t, "JABAAA", template.Header.Text.Parts[0].Text)
	assert.Equal(t, TemplateItemTypeVar, template.Header.Text.Parts[1].Type)
	assert.Equal(t, TemplateVarCustom, template.Header.Text.Parts[1].VarType)
	assert.Equal(t, []string{"AAAAAA"}, template.Header.Text.Example)

	assert.Equal(t, "https://example.com/file/123.png", template.Header.Image.Example)
	assert.Equal(t, "https://example.com/file/123.pdf", template.Header.Document.Example)
	assert.Equal(t, "https://example.com/file/123.mp4", template.Header.Video.Example)
	assert.Equal(t, "footer_0", template.Footer)

	assert.Equal(t, PhoneNumber, template.Buttons[0].Type)
	assert.Equal(t, "your-phone-button-text", template.Buttons[0].Text)
	assert.Equal(t, "+79895553535", template.Buttons[0].PhoneNumber)

	assert.Equal(t, QuickReply, template.Buttons[1].Type)
	assert.Equal(t, "Yes", template.Buttons[1].Text)

	assert.Equal(t, URL, template.Buttons[2].Type)
	assert.Equal(t, "button", template.Buttons[2].Text)
	assert.Equal(t, "https://example.com/file/{{1}}", template.Buttons[2].URL)
	assert.Equal(t, []string{"https://www.website.com/dynamic-url-example"}, template.Buttons[2].Example)

	assert.Equal(t, "APPROVED", template.VerificationStatus)

	data, err := json.Marshal(template.BodyTemplate)
	assert.NoError(t, err)
	assert.Equal(t, `["Text_0",{"var":"custom"}]`, string(data))
}

func TestClient_ListMGChannelEmptyHeaderButtons(t *testing.T) {
	defer gock.Off()
	gock.New(crmURL).
		Get("/reference/mg-channels/templates").
		MatchParams(map[string]string{
			"limit":      "1",
			"page":       "1",
			"channel_id": "1",
		}).
		Reply(http.StatusOK).
		JSON(`{
    "success": true,
    "pagination": {
        "limit": 1,
        "totalCount": 1,
        "currentPage": 1,
        "totalPageCount": 1
    },
    "templates": [
        {
            "id": 12,
            "externalId": 0,
            "channel": {
                "id": 1,
                "externalId": 1
            },
            "name": "name_0"
		}
	]
}`)

	resp, code, err := client().ListMGChannelTemplates(1, 1, 1)

	assert.NoError(t, err)
	assert.True(t, statuses[code])
	assert.NotEmpty(t, resp.Pagination)
	assert.NotEmpty(t, resp.Templates)
	assert.Nil(t, resp.Templates[0].Header)
	assert.Nil(t, resp.Templates[0].Buttons)
}

func TestClient_EditMGChannelTemplate(t *testing.T) {
	defer gock.Off()

	tmplsJSON := getMGTemplatesForEdit()
	var tmpls []MGChannelTemplate
	assert.NoError(t, json.Unmarshal([]byte(tmplsJSON), &tmpls))
	request := EditMGChannelTemplateRequest{Templates: tmpls, Removed: []int{1, 2, 3}}
	reqValue := url.Values{
		"templates": {tmplsJSON},
		"removed":   {"[1,2,3]"},
	}
	gock.New(crmURL).
		Post("reference/mg-channels/templates/edit").
		Body(strings.NewReader(reqValue.Encode())).
		Reply(http.StatusOK)

	code, err := client().EditMGChannelTemplate(request)
	assert.NoError(t, err)
	assert.True(t, statuses[code])

	reqValue = url.Values{
		"templates": {tmplsJSON},
		"removed":   {"[]"},
	}

	gock.New(crmURL).
		Post("reference/mg-channels/templates/edit").
		Body(strings.NewReader(reqValue.Encode())).
		Reply(http.StatusOK)

	request = EditMGChannelTemplateRequest{Templates: tmpls}
	code, err = client().EditMGChannelTemplate(request)
	assert.NoError(t, err)
	assert.True(t, statuses[code])
}

func TestClient_StoreOffers(t *testing.T) {
	cl := client()

	gock.New(cl.URL).
		Get(prefix+"/store/offers").
		MatchParam("filter[active]", "1").
		MatchParam("filter[ids][]", "76").
		MatchParam("filter[externalIds][]", "offer-external-id").
		MatchParam("filter[xmlIds][]", "offer-xml-id").
		MatchParam("filter[articles][]", "Артикул").
		MatchParam("filter[name]", "Название").
		MatchParam("filter[sites][]", "main").
		MatchParam("filter[catalogs][]", "2").
		MatchParam("filter[groups][]", "10").
		MatchParam("filter[priceType]", "base").
		MatchParam("filter[properties][color]", "red").
		MatchParam("filter[sinceId]", "75").
		MatchParam("filter[minPrice]", "100").
		MatchParam("filter[maxPrice]", "10000").
		MatchParam("filter[minQuantity]", "1").
		MatchParam("filter[maxQuantity]", "10").
		MatchParam("limit", "20").
		MatchParam("page", "1").
		Reply(http.StatusOK).
		JSON(getStoreOfferResponse())

	a := 1
	f := OffersRequest{
		OffersFilter: OffersFilter{
			Ids:         []int{76},
			ExternalIDs: []string{"offer-external-id"},
			XMLIDs:      []string{"offer-xml-id"},
			Articles:    []string{"Артикул"},
			Name:        "Название",
			Sites:       []string{"main"},
			Catalogs:    []int{2},
			Groups:      []int{10},
			PriceType:   "base",
			Active:      &a,
			Properties:  map[string]string{"color": "red"},
			SinceID:     75,
			MinPrice:    100,
			MaxPrice:    10000,
			MinQuantity: 1,
			MaxQuantity: 10,
		},
		Limit: 20,
		Page:  1,
	}

	resp, status, err := cl.StoreOffers(f)

	if err != nil {
		t.Errorf("%v", err)
	}

	if !statuses[status] {
		t.Errorf("%v", err)
	}

	if resp.Success != true {
		t.Errorf("%v", err)
	}

	assert.Len(t, resp.Offers, 1)
	assert.Equal(t, 76, resp.Offers[0].ID)
	assert.Equal(t, "offer-external-id", resp.Offers[0].ExternalID)
	assert.Equal(t, "offer-xml-id", resp.Offers[0].XMLID)
	assert.Equal(t, "main", resp.Offers[0].Site)
	assert.Equal(t, "Название\nПеревод строки", resp.Offers[0].Name)
	assert.Equal(t, "Артикул", resp.Offers[0].Article)
	assert.Equal(t, "20", resp.Offers[0].VatRate)
	assert.Equal(t, 222, resp.Offers[0].Product.ID)
	assert.Equal(t, 2, resp.Offers[0].Product.CatalogID)
	assert.Equal(t, ProductType("product"), resp.Offers[0].Product.Type)
	assert.Equal(t, "product-article", resp.Offers[0].Product.Article)
	assert.Equal(t, "Товар", resp.Offers[0].Product.Name)
	assert.Equal(t, "https://example.com/product", resp.Offers[0].Product.URL)
	assert.Equal(t, "https://example.com/product.jpg", resp.Offers[0].Product.ImageURL)
	assert.Equal(t, "Описание товара", resp.Offers[0].Product.Description)
	assert.True(t, resp.Offers[0].Product.Popular)
	assert.True(t, resp.Offers[0].Product.Stock)
	assert.True(t, resp.Offers[0].Product.Novelty)
	assert.True(t, resp.Offers[0].Product.Recommended)
	assert.Len(t, resp.Offers[0].Product.Options, 1)
	assert.Len(t, resp.Offers[0].Product.Groups, 1)
	assert.Equal(t, 10, resp.Offers[0].Product.Groups[0].ID)
	assert.Equal(t, "group-external-id", resp.Offers[0].Product.Groups[0].ExternalID)
	assert.Equal(t, "product-external-id", resp.Offers[0].Product.ExternalID)
	assert.Equal(t, "Производитель", resp.Offers[0].Product.Manufacturer)
	assert.Equal(t, "2024-01-02 03:04:05", resp.Offers[0].Product.UpdatedAt)
	assert.True(t, resp.Offers[0].Product.Active)
	assert.Equal(t, float32(5), resp.Offers[0].Product.Quantity)
	assert.True(t, resp.Offers[0].Product.Markable)
	assert.Equal(t, "chestny_znak", resp.Offers[0].Product.MarkingProvider)
	assert.Equal(t, "base", resp.Offers[0].Prices[0].PriceType)
	assert.Equal(t, float32(10000), resp.Offers[0].Prices[0].Price)
	assert.Equal(t, "RUB", resp.Offers[0].Prices[0].Currency)
	assert.Equal(t, float32(10), resp.Offers[0].PurchasePrice)
	assert.Equal(t, float32(5), resp.Offers[0].Quantity)
	assert.Equal(t, float32(1.5), resp.Offers[0].Weight)
	assert.Equal(t, float32(10), resp.Offers[0].Length)
	assert.Equal(t, float32(20), resp.Offers[0].Width)
	assert.Equal(t, float32(30), resp.Offers[0].Height)
	assert.Equal(t, "red", resp.Offers[0].Properties["color"])
	assert.True(t, resp.Offers[0].Active)
	assert.Equal(t, "1234567890", resp.Offers[0].Barcode)
	assert.Equal(t, "pc", resp.Offers[0].Unit.Code)
}
