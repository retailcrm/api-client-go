package retailcrm

import (
	"context"
	"encoding/json"
	"net/http"
	"reflect"
	"strings"
	"sync"
)

// ByID is "id" constant to use as `by` property in methods.
const ByID = "id"

// ByExternalID is "externalId" constant to use as `by` property in methods.
const ByExternalID = "externalId"

// HTTPStatusUnknown is a status code returned by `/api/v5/customers/upload`,
// `/api/v5/customers-corporate/upload`, `/api/v5/orders/upload`, and
// `/api/v5/web-analytics/sources/upload`.
const HTTPStatusUnknown = 460

// Client type.
type Client struct {
	ctx         context.Context
	URL         string
	Key         string
	Debug       bool
	httpClient  *http.Client
	logger      BasicLogger
	limiter     Limiter
	maxAttempts uint // Maximum number of retry attempts (0 = infinite).
	mutex       sync.RWMutex
}

// Pagination type.
type Pagination struct {
	Limit          int `json:"limit,omitempty"`
	TotalCount     int `json:"totalCount,omitempty"`
	CurrentPage    int `json:"currentPage,omitempty"`
	TotalPageCount int `json:"totalPageCount,omitempty"`
}

// Address type.
type Address struct {
	ID          int    `json:"id,omitempty"`
	Index       string `json:"index,omitempty"`
	CountryIso  string `json:"countryIso,omitempty"`
	Region      string `json:"region,omitempty"`
	RegionID    int    `json:"regionId,omitempty"`
	City        string `json:"city,omitempty"`
	CityID      int    `json:"cityId,omitempty"`
	CityType    string `json:"cityType,omitempty"`
	Street      string `json:"street,omitempty"`
	StreetID    int    `json:"streetId,omitempty"`
	StreetType  string `json:"streetType,omitempty"`
	Building    string `json:"building,omitempty"`
	Flat        string `json:"flat,omitempty"`
	Floor       int    `json:"floor,omitempty"`
	Block       int    `json:"block,omitempty"`
	House       string `json:"house,omitempty"`
	Housing     string `json:"housing,omitempty"`
	Metro       string `json:"metro,omitempty"`
	Notes       string `json:"notes,omitempty"`
	Text        string `json:"text,omitempty"`
	ExternalID  string `json:"externalId,omitempty"`
	Name        string `json:"name,omitempty"`
	Coordinates *Point `json:"coordinates,omitempty"`
}

// Point type.
type Point struct {
	Latitude  float64 `json:"latitude,omitempty"`
	Longitude float64 `json:"longitude,omitempty"`
}

// GeoID type. Can be empty string.
type GeoID json.Number

// StringOrNumber stores API fields that are documented as strings, but may be returned as JSON numbers.
type StringOrNumber string

// GeoHierarchyRow type.
type GeoHierarchyRow struct {
	Country  string `json:"country,omitempty"`
	Region   string `json:"region,omitempty"`
	RegionID GeoID  `json:"regionId,omitempty"`
	City     string `json:"city,omitempty"`
	CityID   GeoID  `json:"cityId,omitempty"`
}

// Source type.
type Source struct {
	Source   string                    `json:"source,omitempty"`
	Medium   string                    `json:"medium,omitempty"`
	Campaign string                    `json:"campaign,omitempty"`
	Keyword  string                    `json:"keyword,omitempty"`
	Content  string                    `json:"content,omitempty"`
	ClientID string                    `json:"clientId,omitempty"`
	Site     string                    `json:"site,omitempty"`
	Order    *LinkedOrder              `json:"order,omitempty"`
	Customer *SerializedEntityCustomer `json:"customer,omitempty"`
}

// Contragent type.
type Contragent struct {
	ContragentType    string `json:"contragentType,omitempty"`
	LegalName         string `json:"legalName,omitempty"`
	LegalAddress      string `json:"legalAddress,omitempty"`
	INN               string `json:"INN,omitempty"`
	OKPO              string `json:"OKPO,omitempty"`
	KPP               string `json:"KPP,omitempty"`
	OGRN              string `json:"OGRN,omitempty"`
	OGRNIP            string `json:"OGRNIP,omitempty"`
	CertificateNumber string `json:"certificateNumber,omitempty"`
	CertificateDate   string `json:"certificateDate,omitempty"`
	BIK               string `json:"BIK,omitempty"`
	Bank              string `json:"bank,omitempty"`
	BankAddress       string `json:"bankAddress,omitempty"`
	CorrAccount       string `json:"corrAccount,omitempty"`
	BankAccount       string `json:"bankAccount,omitempty"`
}

// APIKey type.
type APIKey struct {
	Current bool `json:"current,omitempty"`
}

// Property type.
type Property struct {
	Code      string   `json:"code,omitempty"`
	Name      string   `json:"name,omitempty"`
	Value     string   `json:"value,omitempty"`
	Sites     []string `json:"sites,omitempty"`
	IsNumeric bool     `json:"isNumeric,omitempty"`
	Visible   bool     `json:"visible,omitempty"`
	Variative bool     `json:"variative,omitempty"`
}

// ProductPropertyValue type.
type ProductPropertyValue struct {
	Property    Property `json:"property,omitempty"`
	Value       string   `json:"value,omitempty"`
	OffersCount int      `json:"offersCount,omitempty"`
}

// IdentifiersPair type.
type IdentifiersPair struct {
	ID         int    `json:"id,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	Name       string `json:"name,omitempty"`
}

// DeliveryTime type.
type DeliveryTime struct {
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Custom string `json:"custom,omitempty"`
}

/**
Customer related types
*/

// Customer type.
type Customer struct {
	ID                           int                       `json:"id,omitempty"`
	Type                         string                    `json:"type,omitempty"`
	ExternalID                   string                    `json:"externalId,omitempty"`
	FirstName                    string                    `json:"firstName,omitempty"`
	LastName                     string                    `json:"lastName,omitempty"`
	Patronymic                   string                    `json:"patronymic,omitempty"`
	Sex                          string                    `json:"sex,omitempty"`
	PresumableSex                string                    `json:"presumableSex,omitempty"`
	Email                        string                    `json:"email,omitempty"`
	Phones                       []Phone                   `json:"phones,omitempty"`
	Address                      *Address                  `json:"address,omitempty"`
	CreatedAt                    string                    `json:"createdAt,omitempty"`
	Birthday                     string                    `json:"birthday,omitempty"`
	ManagerID                    int                       `json:"managerId,omitempty"`
	Vip                          bool                      `json:"vip,omitempty"`
	Bad                          bool                      `json:"bad,omitempty"`
	IsContact                    bool                      `json:"isContact,omitempty"`
	Site                         string                    `json:"site,omitempty"`
	Source                       *Source                   `json:"source,omitempty"`
	Contragent                   *Contragent               `json:"contragent,omitempty"`
	PersonalDiscount             float32                   `json:"personalDiscount,omitempty"`
	CumulativeDiscount           float32                   `json:"cumulativeDiscount,omitempty"`
	DiscountCardNumber           string                    `json:"discountCardNumber,omitempty"`
	EmailMarketingUnsubscribedAt string                    `json:"emailMarketingUnsubscribedAt,omitempty"`
	AvgMarginSumm                float32                   `json:"avgMarginSumm,omitempty"`
	MarginSumm                   float32                   `json:"marginSumm,omitempty"`
	TotalSumm                    float32                   `json:"totalSumm,omitempty"`
	AverageSumm                  float32                   `json:"averageSumm,omitempty"`
	OrdersCount                  int                       `json:"ordersCount,omitempty"`
	CostSumm                     float32                   `json:"costSumm,omitempty"`
	MaturationTime               int                       `json:"maturationTime,omitempty"`
	FirstClientID                string                    `json:"firstClientId,omitempty"`
	LastClientID                 string                    `json:"lastClientId,omitempty"`
	BrowserID                    string                    `json:"browserId,omitempty"`
	MgCustomerID                 string                    `json:"mgCustomerId,omitempty"`
	MgCustomers                  []MGCustomer              `json:"mgCustomers,omitempty"`
	PhotoURL                     string                    `json:"photoUrl,omitempty"`
	Subscribed                   bool                      `json:"subscribed,omitempty"`
	AttachedTag                  string                    `json:"attachedTag,omitempty"`
	Nickname                     string                    `json:"nickName,omitempty"`
	CustomFields                 CustomFieldMap            `json:"customFields,omitempty"`
	Tags                         []Tag                     `json:"tags,omitempty"`
	Segments                     []Segment                 `json:"segments,omitempty"`
	CustomerSubscriptions        []CustomerSubscription    `json:"customerSubscriptions,omitempty"`
	MainAddress                  *IdentifiersPair          `json:"mainAddress,omitempty"`
	MainCustomerContact          *CorporateCustomerContact `json:"mainCustomerContact,omitempty"`
	MainCompany                  *IdentifiersPair          `json:"mainCompany,omitempty"`
}

// PushTokenCustomer identifies the customer who owns a mobile application push token.
type PushTokenCustomer struct {
	ID         int    `json:"id,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	BrowserID  string `json:"browserId,omitempty"`
	Site       string `json:"site,omitempty"`
}

// PushTokenInput contains mobile application push token data for batch creation or editing.
type PushTokenInput struct {
	Customer   PushTokenCustomer `json:"customer"`
	Token      string            `json:"token,omitempty"` // Deprecated: use FID.
	FID        string            `json:"fid,omitempty"`
	Type       string            `json:"type"`
	DeviceType string            `json:"deviceType"`
	Categories []string          `json:"categories,omitempty"`
}

// PushCategory describes a mobile push notification category.
type PushCategory struct {
	ID        int    `json:"id,omitempty"`
	Name      string `json:"name,omitempty"`
	Code      string `json:"code,omitempty"`
	Active    bool   `json:"active,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
}

// PushToken describes a customer's mobile application push token.
type PushToken struct {
	ID         int               `json:"id,omitempty"`
	Customer   PushTokenCustomer `json:"customer,omitempty"`
	Token      string            `json:"token,omitempty"` // Deprecated: use FID.
	FID        string            `json:"fid,omitempty"`
	Type       string            `json:"type,omitempty"`
	DeviceType string            `json:"deviceType,omitempty"`
	Categories []PushCategory    `json:"categories,omitempty"`
	CreatedAt  string            `json:"createdAt,omitempty"`
}

// MGCustomer type.
type MGCustomer struct {
	ID         int            `json:"id,omitempty"`
	ExternalID StringOrNumber `json:"externalId,omitempty"`
	MGChannel  *MGChannel     `json:"mgChannel,omitempty"`
}

// CustomerSubscription type.
type CustomerSubscription struct {
	Subscription *Subscription `json:"subscription,omitempty"`
	Subscribed   bool          `json:"subscribed,omitempty"`
	ChangedAt    string        `json:"changedAt,omitempty"`
}

// Subscription type.
type Subscription struct {
	ID            int    `json:"id,omitempty"`
	Channel       string `json:"channel,omitempty"`
	Name          string `json:"name,omitempty"`
	Code          string `json:"code,omitempty"`
	Active        bool   `json:"active,omitempty"`
	AutoSubscribe bool   `json:"autoSubscribe,omitempty"`
	Ordering      int    `json:"ordering,omitempty"`
}

// CustomerSubscriptionEdit type.
type CustomerSubscriptionEdit struct {
	Channel      string `json:"channel,omitempty"`
	Subscription string `json:"subscription,omitempty"`
	Active       bool   `json:"active"`
	MessageID    int    `json:"messageId,omitempty"`
}

// CorporateCustomer type.
type CorporateCustomer struct {
	ID                 int                        `json:"id,omitempty"`
	ExternalID         string                     `json:"externalId,omitempty"`
	Nickname           string                     `json:"nickName,omitempty"`
	CreatedAt          string                     `json:"createdAt,omitempty"`
	Vip                bool                       `json:"vip,omitempty"`
	Bad                bool                       `json:"bad,omitempty"`
	CustomFields       CustomFieldMap             `json:"customFields,omitempty"`
	PersonalDiscount   float32                    `json:"personalDiscount,omitempty"`
	DiscountCardNumber string                     `json:"discountCardNumber,omitempty"`
	ManagerID          int                        `json:"managerId,omitempty"`
	Source             *Source                    `json:"source,omitempty"`
	CustomerContacts   []CorporateCustomerContact `json:"customerContacts,omitempty"`
	Companies          []Company                  `json:"companies,omitempty"`
	Addresses          []CorporateCustomerAddress `json:"addresses,omitempty"`
}

type CorporateCustomerContact struct {
	IsMain    bool                             `json:"isMain,omitempty"`
	Customer  CorporateCustomerContactCustomer `json:"customer,omitempty"`
	Companies []IdentifiersPair                `json:"companies,omitempty"`
}

// CorporateCustomerAddress type. Address didn't inherited in order to simplify declaration.
type CorporateCustomerAddress struct {
	ID           int    `json:"id,omitempty"`
	Index        string `json:"index,omitempty"`
	CountryISO   string `json:"countryIso,omitempty"`
	Region       string `json:"region,omitempty"`
	RegionID     int    `json:"regionId,omitempty"`
	City         string `json:"city,omitempty"`
	CityID       int    `json:"cityId,omitempty"`
	CityType     string `json:"cityType,omitempty"`
	Street       string `json:"street,omitempty"`
	StreetID     int    `json:"streetId,omitempty"`
	StreetType   string `json:"streetType,omitempty"`
	Building     string `json:"building,omitempty"`
	Flat         string `json:"flat,omitempty"`
	IntercomCode string `json:"intercomCode,omitempty"`
	Floor        int    `json:"floor,omitempty"`
	Block        int    `json:"block,omitempty"`
	House        string `json:"house,omitempty"`
	Housing      string `json:"housing,omitempty"`
	Metro        string `json:"metro,omitempty"`
	Notes        string `json:"notes,omitempty"`
	Text         string `json:"text,omitempty"`
	ExternalID   string `json:"externalId,omitempty"`
	Name         string `json:"name,omitempty"`
}

type CorporateCustomerContactCustomer struct {
	ID         int    `json:"id,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	BrowserID  string `json:"browserId,omitempty"`
	Site       string `json:"site,omitempty"`
}

// CartCustomer type.
type CartCustomer struct {
	ID         int    `json:"id,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	Site       string `json:"site,omitempty"`
	BrowserID  string `json:"browserId,omitempty"`
	GaClientID string `json:"gaClientId,omitempty"`
}

type Company struct {
	ID            int              `json:"id,omitempty"`
	IsMain        bool             `json:"isMain,omitempty"`
	ExternalID    string           `json:"externalId,omitempty"`
	Customer      *Customer        `json:"customer,omitempty"`
	Active        bool             `json:"active,omitempty"`
	Name          string           `json:"name,omitempty"`
	Brand         string           `json:"brand,omitempty"`
	Site          string           `json:"site,omitempty"`
	CreatedAt     string           `json:"createdAt,omitempty"`
	Contragent    *Contragent      `json:"contragent,omitempty"`
	Address       *IdentifiersPair `json:"address,omitempty"`
	CustomFields  CustomFieldMap   `json:"customFields,omitempty"`
	AvgMarginSumm float32          `json:"avgMarginSumm,omitempty"`
	MarginSumm    float32          `json:"marginSumm,omitempty"`
	TotalSumm     float32          `json:"totalSumm,omitempty"`
	AverageSumm   float32          `json:"averageSumm,omitempty"`
	OrdersCount   int              `json:"ordersCount,omitempty"`
	CostSumm      float32          `json:"costSumm,omitempty"`
}

// CorporateCustomerNote type.
type CorporateCustomerNote struct {
	ManagerID int              `json:"managerId,omitempty"`
	Text      string           `json:"text,omitempty"`
	Customer  *IdentifiersPair `json:"customer,omitempty"`
}

// Phone type.
type Phone struct {
	Number string `json:"number,omitempty"`
}

// CustomerHistoryRecord type.
type CustomerHistoryRecord struct {
	ID        int                        `json:"id,omitempty"`
	CreatedAt string                     `json:"createdAt,omitempty"`
	Created   bool                       `json:"created,omitempty"`
	Deleted   bool                       `json:"deleted,omitempty"`
	Source    string                     `json:"source,omitempty"`
	Field     string                     `json:"field,omitempty"`
	OldValue  interface{}                `json:"oldValue,omitempty"`
	NewValue  interface{}                `json:"newValue,omitempty"`
	User      *User                      `json:"user,omitempty"`
	APIKey    *APIKey                    `json:"apiKey,omitempty"`
	Customer  *Customer                  `json:"customer,omitempty"`
	Address   *CustomerAddressWithIsMain `json:"address,omitempty"`
}

type CustomerAddressWithIsMain struct {
	ID         int    `json:"id"`
	ExternalID string `json:"externalId,omitempty"`
	Name       string `json:"name,omitempty"`
	IsMain     bool   `json:"isMain"`
}

// CorporateCustomerHistoryRecord type.
type CorporateCustomerHistoryRecord struct {
	ID                int                `json:"id,omitempty"`
	CreatedAt         string             `json:"createdAt,omitempty"`
	Created           bool               `json:"created,omitempty"`
	Deleted           bool               `json:"deleted,omitempty"`
	Source            string             `json:"source,omitempty"`
	Field             string             `json:"field,omitempty"`
	OldValue          interface{}        `json:"oldValue,omitempty"`
	NewValue          interface{}        `json:"newValue,omitempty"`
	User              *User              `json:"user,omitempty"`
	APIKey            *APIKey            `json:"apiKey,omitempty"`
	CorporateCustomer *CorporateCustomer `json:"corporateCustomer,omitempty"`
}

/**
Order related types
*/

type OrderPayments map[string]OrderPayment
type StringMap map[string]string
type CustomFieldMap map[string]interface{}
type Properties map[string]Property
type ConfigurationTranslation map[string]string

// Order type.
type Order struct {
	ID                            int                   `json:"id,omitempty"`
	Slug                          int                   `json:"slug,omitempty"`
	ExternalID                    string                `json:"externalId,omitempty"`
	Number                        string                `json:"number,omitempty"`
	FirstName                     string                `json:"firstName,omitempty"`
	LastName                      string                `json:"lastName,omitempty"`
	Patronymic                    string                `json:"patronymic,omitempty"`
	Email                         string                `json:"email,omitempty"`
	Phone                         string                `json:"phone,omitempty"`
	AdditionalPhone               string                `json:"additionalPhone,omitempty"`
	CreatedAt                     string                `json:"createdAt,omitempty"`
	StatusUpdatedAt               string                `json:"statusUpdatedAt,omitempty"`
	ManagerID                     int                   `json:"managerId,omitempty"`
	Mark                          int                   `json:"mark,omitempty"`
	Call                          bool                  `json:"call,omitempty"`
	Expired                       bool                  `json:"expired,omitempty"`
	FromAPI                       bool                  `json:"fromApi,omitempty"`
	MarkDatetime                  string                `json:"markDatetime,omitempty"`
	CustomerComment               string                `json:"customerComment,omitempty"`
	ManagerComment                string                `json:"managerComment,omitempty"`
	Status                        string                `json:"status,omitempty"`
	StatusComment                 string                `json:"statusComment,omitempty"`
	FullPaidAt                    string                `json:"fullPaidAt,omitempty"`
	Site                          string                `json:"site,omitempty"`
	OrderType                     string                `json:"orderType,omitempty"`
	OrderMethod                   string                `json:"orderMethod,omitempty"`
	CountryIso                    string                `json:"countryIso,omitempty"`
	Summ                          float32               `json:"summ,omitempty"`
	TotalSumm                     float32               `json:"totalSumm,omitempty"`
	PrepaySum                     float32               `json:"prepaySum,omitempty"`
	PurchaseSumm                  float32               `json:"purchaseSumm,omitempty"`
	DiscountManualAmount          float32               `json:"discountManualAmount,omitempty"`
	DiscountManualPercent         float32               `json:"discountManualPercent,omitempty"`
	PersonalDiscountPercent       float32               `json:"personalDiscountPercent,omitempty"`
	Weight                        float32               `json:"weight,omitempty"`
	Length                        int                   `json:"length,omitempty"`
	Width                         int                   `json:"width,omitempty"`
	Height                        int                   `json:"height,omitempty"`
	ShipmentStore                 string                `json:"shipmentStore,omitempty"`
	ShipmentDate                  string                `json:"shipmentDate,omitempty"`
	ClientID                      string                `json:"clientId,omitempty"`
	Shipped                       bool                  `json:"shipped,omitempty"`
	UploadedToExternalStoreSystem bool                  `json:"uploadedToExternalStoreSystem,omitempty"`
	Source                        *Source               `json:"source,omitempty"`
	Contragent                    *Contragent           `json:"contragent,omitempty"`
	Customer                      *Customer             `json:"customer,omitempty"`
	Contact                       *Customer             `json:"contact,omitempty"`
	Company                       *Company              `json:"company,omitempty"`
	Delivery                      *OrderDelivery        `json:"delivery,omitempty"`
	Marketplace                   *OrderMarketplace     `json:"marketplace,omitempty"`
	Items                         []OrderItem           `json:"items,omitempty"`
	CustomFields                  CustomFieldMap        `json:"customFields,omitempty"`
	Payments                      OrderPayments         `json:"payments,omitempty"`
	ApplyRound                    *bool                 `json:"applyRound,omitempty"`
	PrivilegeType                 string                `json:"privilegeType,omitempty"`
	LoyaltyLevel                  *LoyaltyLevel         `json:"loyaltyLevel,omitempty"`
	LoyaltyEventDiscountID        int                   `json:"loyaltyEventDiscountId,omitempty"`
	LoyaltyEventDiscount          *LoyaltyEventDiscount `json:"loyaltyEventDiscount,omitempty"`
	DialogID                      int                   `json:"dialogId,omitempty"`
	IsFromCart                    bool                  `json:"isFromCart,omitempty"`
	Links                         []OrderLink           `json:"links,omitempty"`
	Currency                      string                `json:"currency,omitempty"`

	BonusesCreditTotal float32 `json:"bonusesCreditTotal,omitempty"`
	BonusesChargeTotal float32 `json:"bonusesChargeTotal,omitempty"`
}

// LinkedOrder type.
type LinkedOrder struct {
	Number     string `json:"number,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	ID         int    `json:"id,omitempty"`
}

// OrderLink type.
type OrderLink struct {
	Comment   string      `json:"comment,omitempty"`
	CreatedAt string      `json:"createdAt,omitempty"`
	Order     LinkedOrder `json:"order,omitempty"`
}

// SerializedOrderLink type.
type SerializedOrderLink struct {
	Comment   string        `json:"comment,omitempty"`
	CreatedAt string        `json:"createdAt,omitempty"`
	Orders    []LinkedOrder `json:"orders,omitempty"`
}

// ClearCartOrder type.
type ClearCartOrder struct {
	ID         int    `json:"id,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	Number     string `json:"number,omitempty"`
}

// ClientID type.
type ClientID struct {
	Value    string                   `json:"value"`
	CreateAt string                   `json:"createAt,omitempty"`
	Site     string                   `json:"site,omitempty"`
	Customer SerializedEntityCustomer `json:"customer,omitempty"`
	Order    LinkedOrder              `json:"order,omitempty"`
}

// Currency type.
type Currency struct {
	Code                    string  `json:"code,omitempty"`
	ID                      int     `json:"id,omitempty"`
	ManualConvertNominal    int     `json:"manualConvertNominal,omitempty"`
	AutoConvertExtraPercent int     `json:"autoConvertExtraPercent,omitempty"`
	IsBase                  bool    `json:"isBase,omitempty"`
	IsAutoConvert           bool    `json:"isAutoConvert,omitempty"`
	ManualConvertValue      float32 `json:"manualConvertValue,omitempty"`
}

// PaymentCheckResult type.
type PaymentCheckResult struct {
	Success      bool   `json:"success"`
	ErrorMessage string `json:"errorMsg,omitempty"`
}

// PaymentCreateInvoiceResult type.
type PaymentCreateInvoiceResult struct {
	Link string `json:"link,omitempty"`
}

// PaymentInvoice type.
type PaymentInvoice struct {
	CreatedAt           string                 `json:"createdAt,omitempty"`
	CustomerID          int                    `json:"customerId,omitempty"`
	OrderID             int                    `json:"orderId,omitempty"`
	PaymentID           int                    `json:"paymentId,omitempty"`
	Amount              interface{}            `json:"amount,omitempty"`
	Currency            string                 `json:"currency,omitempty"`
	Email               string                 `json:"email,omitempty"`
	Phone               string                 `json:"phone,omitempty"`
	Status              string                 `json:"status,omitempty"`
	StatusMessage       string                 `json:"statusMessage,omitempty"`
	ExternalID          string                 `json:"externalId,omitempty"`
	InvoiceUUID         string                 `json:"invoiceUuid,omitempty"`
	InvoiceType         string                 `json:"invoiceType,omitempty"`
	Link                string                 `json:"link,omitempty"`
	ErrorMessage        string                 `json:"errorMsg,omitempty"`
	PaidAt              string                 `json:"paidAt,omitempty"`
	ExpiredAt           string                 `json:"expiredAt,omitempty"`
	CancellationDetails string                 `json:"cancellationDetails,omitempty"`
	Refundable          bool                   `json:"refundable,omitempty"`
	Cancellable         bool                   `json:"cancellable,omitempty"`
	Refunds             []PaymentInvoiceRefund `json:"refunds,omitempty"`
	DiscountAmount      interface{}            `json:"discountAmount,omitempty"`
}

// PaymentInvoiceRefund type.
type PaymentInvoiceRefund struct {
	ID         int         `json:"id,omitempty"`
	Status     string      `json:"status,omitempty"`
	ExternalID string      `json:"externalId,omitempty"`
	Comment    string      `json:"comment,omitempty"`
	Amount     interface{} `json:"amount,omitempty"`
	CreatedAt  string      `json:"createdAt,omitempty"`
}

// OrdersStatus type.
type OrdersStatus struct {
	ID         int    `json:"id"`
	ExternalID string `json:"externalId,omitempty"`
	Status     string `json:"status"`
	Group      string `json:"group"`
}

// OrderDelivery type.
type OrderDelivery struct {
	Code            string                `json:"code,omitempty"`
	IntegrationCode string                `json:"integrationCode,omitempty"`
	Cost            float32               `json:"cost,omitempty"`
	NetCost         float32               `json:"netCost,omitempty"`
	VatRate         string                `json:"vatRate,omitempty"`
	Date            string                `json:"date,omitempty"`
	Time            *OrderDeliveryTime    `json:"time,omitempty"`
	Address         *Address              `json:"address,omitempty"`
	Service         *OrderDeliveryService `json:"service,omitempty"`
	Data            *OrderDeliveryData    `json:"data,omitempty"`
}

// OrderDeliveryTime type.
type OrderDeliveryTime struct {
	From   string `json:"from,omitempty"`
	To     string `json:"to,omitempty"`
	Custom string `json:"custom,omitempty"`
}

// OrderDeliveryService type.
type OrderDeliveryService struct {
	Name         string `json:"name,omitempty"`
	Code         string `json:"code,omitempty"`
	Active       bool   `json:"active,omitempty"`
	DeliveryType string `json:"deliveryType,omitempty"`
}

// OrderDeliveryDataBasic type.
type OrderDeliveryDataBasic struct {
	ExternalID                       string                      `json:"externalId,omitempty"`
	TrackNumber                      string                      `json:"trackNumber,omitempty"`
	Status                           string                      `json:"status,omitempty"`
	Locked                           bool                        `json:"locked,omitempty"`
	PickuppointAddress               string                      `json:"pickuppointAddress,omitempty"`
	Days                             StringOrNumber              `json:"days,omitempty"`
	StatusText                       string                      `json:"statusText,omitempty"`
	StatusDate                       string                      `json:"statusDate,omitempty"`
	Tariff                           string                      `json:"tariff,omitempty"`
	TariffName                       string                      `json:"tariffName,omitempty"`
	PickuppointID                    string                      `json:"pickuppointId,omitempty"`
	PickuppointName                  string                      `json:"pickuppointName,omitempty"`
	PickuppointSchedule              string                      `json:"pickuppointSchedule,omitempty"`
	PickuppointPhone                 string                      `json:"pickuppointPhone,omitempty"`
	PickuppointCoordinateLatitude    float64                     `json:"pickuppointCoordinateLatitude,omitempty"`
	PickuppointCoordinateLongitude   float64                     `json:"pickuppointCoordinateLongitude,omitempty"`
	PayerType                        string                      `json:"payerType,omitempty"`
	StatusComment                    string                      `json:"statusComment,omitempty"`
	Cost                             float32                     `json:"cost,omitempty"`
	MinTerm                          int                         `json:"minTerm,omitempty"`
	MaxTerm                          int                         `json:"maxTerm,omitempty"`
	ShipmentpointID                  string                      `json:"shipmentpointId,omitempty"`
	ShipmentpointName                string                      `json:"shipmentpointName,omitempty"`
	ShipmentpointAddress             string                      `json:"shipmentpointAddress,omitempty"`
	ShipmentpointSchedule            string                      `json:"shipmentpointSchedule,omitempty"`
	ShipmentpointPhone               string                      `json:"shipmentpointPhone,omitempty"`
	ShipmentpointCoordinateLatitude  float64                     `json:"shipmentpointCoordinateLatitude,omitempty"`
	ShipmentpointCoordinateLongitude float64                     `json:"shipmentpointCoordinateLongitude,omitempty"`
	ExtraData                        StringMap                   `json:"extraData,omitempty"`
	ItemDeclaredValues               []DeliveryItemDeclaredValue `json:"itemDeclaredValues,omitempty"`
	Packages                         []DeliveryPackage           `json:"packages,omitempty"`
	ID                               int                         `json:"id,omitempty"`
	FirstName                        string                      `json:"firstName,omitempty"`
	LastName                         string                      `json:"lastName,omitempty"`
	Patronymic                       string                      `json:"patronymic,omitempty"`
	Active                           bool                        `json:"active,omitempty"`
	Email                            string                      `json:"email,omitempty"`
	Phone                            *Phone                      `json:"phone,omitempty"`
	Description                      string                      `json:"description,omitempty"`
	CourierID                        string                      `json:"courierId,omitempty"`
	ServiceType                      string                      `json:"serviceType,omitempty"`
	Pickuppoint                      string                      `json:"pickuppoint,omitempty"`
	ReceiverWarehouseTypeRef         string                      `json:"receiverWarehouseTypeRef,omitempty"`
	StatusName                       string                      `json:"statusName,omitempty"`
	Price                            float32                     `json:"price,omitempty"`
	ReceiverCity                     string                      `json:"receiverCity,omitempty"`
	ReceiverCityRef                  string                      `json:"receiverCityRef,omitempty"`
	ReceiverStreet                   string                      `json:"receiverStreet,omitempty"`
	ReceiverStreetRef                string                      `json:"receiverStreetRef,omitempty"`
	SeatsAmount                      int                         `json:"seatsAmount,omitempty"`
	CargoType                        string                      `json:"cargoType,omitempty"`
	CargoDescription                 string                      `json:"cargoDescription,omitempty"`
	CashPayerType                    string                      `json:"cashPayerType,omitempty"`
	PaymentForm                      string                      `json:"paymentForm,omitempty"`
	OwnershipForm                    string                      `json:"ownershipForm,omitempty"`
	PackageNumber                    string                      `json:"packageNumber,omitempty"`
	AccompanyingDocument             string                      `json:"accompanyingDocument,omitempty"`
	Notes                            string                      `json:"notes,omitempty"`
	PreferredDeliveryDate            string                      `json:"preferredDeliveryDate,omitempty"`
	TimeInterval                     string                      `json:"timeInterval,omitempty"`
	SaturdayDelivery                 bool                        `json:"saturdayDelivery,omitempty"`
	DeliveryDate                     string                      `json:"deliveryDate,omitempty"`
	DenieReason                      string                      `json:"denieReason,omitempty"`
	BackwardDelivery                 bool                        `json:"backwardDelivery,omitempty"`
	BackwardDeliveryCargoType        string                      `json:"backwardDeliveryCargoType,omitempty"`
	BackwardDeliveryPayerType        string                      `json:"backwardDeliveryPayerType,omitempty"`
	BackwardDeliveryRedeliveryString string                      `json:"backwardDeliveryRedeliveryString,omitempty"`
	AfterpaymentOnGoodsCost          float32                     `json:"afterpaymentOnGoodsCost,omitempty"`
	DeclaredValue                    float32                     `json:"declaredValue,omitempty"`
	SendDate                         string                      `json:"sendDate,omitempty"`
	DeliveryType                     string                      `json:"deliveryType,omitempty"`
	DeliveryName                     string                      `json:"deliveryName,omitempty"`
	PickupType                       string                      `json:"pickupType,omitempty"`
	PickuppointDescription           string                      `json:"pickuppointDescription,omitempty"`
	PlacesCount                      int                         `json:"placesCount,omitempty"`
	Services                         []string                    `json:"services,omitempty"`
	Comment                          string                      `json:"comment,omitempty"`
}

// DeliveryItemDeclaredValue type.
type DeliveryItemDeclaredValue struct {
	OrderProduct OrderProductIdentifier `json:"orderProduct,omitempty"`
	Value        float32                `json:"value,omitempty"`
}

// DeliveryPackage type.
type DeliveryPackage struct {
	PackageID string                `json:"packageId,omitempty"`
	Weight    float32               `json:"weight,omitempty"`
	Length    int                   `json:"length,omitempty"`
	Width     int                   `json:"width,omitempty"`
	Height    int                   `json:"height,omitempty"`
	Items     []DeliveryPackageItem `json:"items,omitempty"`
}

// DeliveryPackageItem type.
type DeliveryPackageItem struct {
	OrderProduct OrderProductIdentifier `json:"orderProduct,omitempty"`
	Quantity     float32                `json:"quantity,omitempty"`
}

// OrderProductIdentifier type.
type OrderProductIdentifier struct {
	ID          int              `json:"id,omitempty"`
	ExternalID  string           `json:"externalId,omitempty"`
	ExternalIDs []CodeValueModel `json:"externalIds,omitempty"`
}

// OrderDeliveryData type.
type OrderDeliveryData struct {
	OrderDeliveryDataBasic
	AdditionalFields map[string]interface{}
}

// DeliveryCalculateOrder type.
type DeliveryCalculateOrder struct {
	Weight   float32                              `json:"weight,omitempty"`
	Length   int                                  `json:"length,omitempty"`
	Width    int                                  `json:"width,omitempty"`
	Height   int                                  `json:"height,omitempty"`
	Items    []DeliveryCalculateOrderProduct      `json:"items,omitempty"`
	Delivery *DeliveryCalculateSerializedDelivery `json:"delivery,omitempty"`
}

// DeliveryCalculateOrderProduct type.
type DeliveryCalculateOrderProduct struct {
	InitialPrice          float32 `json:"initialPrice,omitempty"`
	DiscountManualAmount  float32 `json:"discountManualAmount,omitempty"`
	DiscountManualPercent float32 `json:"discountManualPercent,omitempty"`
	Quantity              float32 `json:"quantity,omitempty"`
}

// DeliveryCalculateSerializedDelivery type.
type DeliveryCalculateSerializedDelivery struct {
	Date    string        `json:"date,omitempty"`
	Time    *DeliveryTime `json:"time,omitempty"`
	Address *Address      `json:"address,omitempty"`
}

// DeliveryCalculation type.
type DeliveryCalculation struct {
	Code        string  `json:"code,omitempty"`
	Available   bool    `json:"available,omitempty"`
	VatRate     string  `json:"vatRate,omitempty"`
	Cost        float32 `json:"cost,omitempty"`
	Description string  `json:"description,omitempty"`
}

// FailedDeliveryCalculation type.
type FailedDeliveryCalculation struct {
	Code    string `json:"code,omitempty"`
	Reason  string `json:"reason,omitempty"`
	Message string `json:"message,omitempty"`
}

// SetCartItem type.
type SetCartItem struct {
	Quantity float64      `json:"quantity,omitempty"`
	Price    float64      `json:"price,omitempty"`
	Offer    SetCartOffer `json:"offer,omitempty"`
}

// SetCartOffer type.
type SetCartOffer struct {
	ID         int    `json:"id,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	XMLID      string `json:"xmlId,omitempty"`
}

// Cart type.
type Cart struct {
	Currency   string     `json:"currency,omitempty"`
	ExternalID string     `json:"externalId,omitempty"`
	DroppedAt  string     `json:"droppedAt,omitempty"`
	ClearedAt  string     `json:"clearedAt,omitempty"`
	Link       string     `json:"link,omitempty"`
	Items      []CartItem `json:"items,omitempty"`
}

// CartItem type.
type CartItem struct {
	ID       int       `json:"id,omitempty"`
	Quantity float64   `json:"quantity,omitempty"`
	Price    float64   `json:"price,omitempty"`
	Offer    CartOffer `json:"offer,omitempty"`
}

// CartOffer type.
type CartOffer struct {
	DisplayName string    `json:"displayName,omitempty"`
	ID          int       `json:"id,omitempty"`
	ExternalID  string    `json:"externalId,omitempty"`
	XMLID       string    `json:"xmlId,omitempty"`
	Name        string    `json:"name,omitempty"`
	Article     string    `json:"article,omitempty"`
	VatRate     string    `json:"vatRate,omitempty"`
	Properties  StringMap `json:"properties,omitempty"`
	Unit        CartUnit  `json:"unit,omitempty"`
	Barcode     string    `json:"barcode,omitempty"`
}

// CartUnit type.
type CartUnit struct {
	Code string `json:"code"`
	Name string `json:"name"`
	Sym  string `json:"sym"`
}

// FavoriteCustomerOffer type.
type FavoriteCustomerOffer struct {
	Offer     Offer  `json:"offer,omitempty"`
	CreatedAt string `json:"createdAt,omitempty"`
}

// UnmarshalJSON method.
func (v *OrderDeliveryData) UnmarshalJSON(b []byte) error {
	var additionalData map[string]interface{}
	err := json.Unmarshal(b, &additionalData)
	if err != nil {
		return err
	}
	err = json.Unmarshal(b, &v.OrderDeliveryDataBasic)
	if err != nil {
		return err
	}
	object := reflect.TypeOf(v.OrderDeliveryDataBasic)

	for i := 0; i < object.NumField(); i++ {
		field := object.Field(i)

		if i, ok := field.Tag.Lookup("json"); ok {
			name := strings.Split(i, ",")[0]
			delete(additionalData, strings.TrimSpace(name))
		} else {
			delete(additionalData, field.Name)
		}
	}

	v.AdditionalFields = additionalData
	return nil
}

// MarshalJSON method.
func (v OrderDeliveryData) MarshalJSON() ([]byte, error) {
	result := map[string]interface{}{}
	data, err := json.Marshal(v.OrderDeliveryDataBasic)
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(data, &result)
	if err != nil {
		return nil, err
	}

	for key, value := range v.AdditionalFields {
		result[key] = value
	}

	return json.Marshal(result)
}

// OrderMarketplace type.
type OrderMarketplace struct {
	Code    string `json:"code,omitempty"`
	OrderID string `json:"orderId,omitempty"`
}

// OrderPayment type.
type OrderPayment struct {
	ID         int     `json:"id,omitempty"`
	ExternalID string  `json:"externalId,omitempty"`
	Type       string  `json:"type,omitempty"`
	Status     string  `json:"status,omitempty"`
	PaidAt     string  `json:"paidAt,omitempty"`
	Amount     float32 `json:"amount,omitempty"`
	Comment    string  `json:"comment,omitempty"`
}

// OrderItem type.
type OrderItem struct {
	ID                    int                     `json:"id,omitempty"`
	ExternalID            string                  `json:"externalId,omitempty"`
	ExternalIDs           []CodeValueModel        `json:"externalIds,omitempty"`
	MarkingCodes          []string                `json:"markingCodes,omitempty"`
	MarkingObjects        []MarkingObject         `json:"markingObjects,omitempty"`
	InitialPrice          float32                 `json:"initialPrice,omitempty"`
	PurchasePrice         float32                 `json:"purchasePrice,omitempty"`
	DiscountTotal         float32                 `json:"discountTotal,omitempty"`
	DiscountManualAmount  float32                 `json:"discountManualAmount,omitempty"`
	DiscountManualPercent float32                 `json:"discountManualPercent,omitempty"`
	ProductName           string                  `json:"productName,omitempty"`
	VatRate               string                  `json:"vatRate,omitempty"`
	CreatedAt             string                  `json:"createdAt,omitempty"`
	Quantity              float32                 `json:"quantity,omitempty"`
	Status                string                  `json:"status,omitempty"`
	Comment               string                  `json:"comment,omitempty"`
	Ordering              int                     `json:"ordering,omitempty"`
	IsCanceled            bool                    `json:"isCanceled,omitempty"`
	Offer                 Offer                   `json:"offer,omitempty"`
	Properties            Properties              `json:"properties,omitempty"`
	PriceType             *PriceType              `json:"priceType,omitempty"`
	Prices                []OrderProductPriceItem `json:"prices,omitempty"`
	BonusesChargeTotal    float32                 `json:"bonusesChargeTotal,omitempty"`
	BonusesCreditTotal    float32                 `json:"bonusesCreditTotal,omitempty"`
	Discounts             []ItemDiscount          `json:"discounts,omitempty"`
}

// MarkingObject type.
type MarkingObject struct {
	Code     string `json:"code,omitempty"`
	Provider string `json:"provider,omitempty"`
}

type ItemDiscount struct {
	Type   DiscountType `json:"type"`
	Amount float32      `json:"amount"`
}

type DiscountType string

const (
	ManualOrderDiscountType   DiscountType = "manual_order"
	ManualProductDiscountType DiscountType = "manual_product"
	LoyaltyLevelDiscountType  DiscountType = "loyalty_level"
	LoyaltyEventDiscountType  DiscountType = "loyalty_event"
	PersonalDiscountType      DiscountType = "loyalty_personal"
	BonusChargeDiscountType   DiscountType = "bonus_charge"
	RoundDiscountType         DiscountType = "round"
)

// OrdersHistoryRecord type.
type OrdersHistoryRecord struct {
	ID         int         `json:"id,omitempty"`
	CreatedAt  string      `json:"createdAt,omitempty"`
	Created    bool        `json:"created,omitempty"`
	Deleted    bool        `json:"deleted,omitempty"`
	Source     string      `json:"source,omitempty"`
	Field      string      `json:"field,omitempty"`
	OldValue   interface{} `json:"oldValue,omitempty"`
	NewValue   interface{} `json:"newValue,omitempty"`
	User       *User       `json:"user,omitempty"`
	APIKey     *APIKey     `json:"apiKey,omitempty"`
	Order      *Order      `json:"order,omitempty"`
	Ancestor   *Order      `json:"ancestor,omitempty"`
	Item       *OrderItem  `json:"item,omitempty"`
	Payment    *Payment    `json:"payment"`
	CombinedTo *Order      `json:"combinedTo,omitempty"`
}

// Pack type.
type Pack struct {
	ID                 int       `json:"id,omitempty"`
	PurchasePrice      float32   `json:"purchasePrice,omitempty"`
	Quantity           float32   `json:"quantity,omitempty"`
	Store              string    `json:"store,omitempty"`
	ShipmentDate       string    `json:"shipmentDate,omitempty"`
	InvoiceNumber      string    `json:"invoiceNumber,omitempty"`
	DeliveryNoteNumber string    `json:"deliveryNoteNumber,omitempty"`
	Item               *PackItem `json:"item,omitempty"`
	ItemID             int       `json:"itemId,omitempty"`
	Unit               *Unit     `json:"unit,omitempty"`
}

// PackItem type.
type PackItem struct {
	ID          int              `json:"id,omitempty"`
	ExternalID  string           `json:"externalId,omitempty"`
	ExternalIDs []CodeValueModel `json:"externalIds,omitempty"`
	Order       *Order           `json:"order,omitempty"`
	Offer       *Offer           `json:"offer,omitempty"`
}

// PacksHistoryRecord type.
type PacksHistoryRecord struct {
	ID        int         `json:"id,omitempty"`
	CreatedAt string      `json:"createdAt,omitempty"`
	Created   bool        `json:"created,omitempty"`
	Deleted   bool        `json:"deleted,omitempty"`
	Source    string      `json:"source,omitempty"`
	Field     string      `json:"field,omitempty"`
	OldValue  interface{} `json:"oldValue,omitempty"`
	NewValue  interface{} `json:"newValue,omitempty"`
	User      *User       `json:"user,omitempty"`
	Pack      *Pack       `json:"pack,omitempty"`
}

// Offer type.
type Offer struct {
	ID            int          `json:"id,omitempty"`
	ExternalID    string       `json:"externalId,omitempty"`
	Name          string       `json:"name,omitempty"`
	DisplayName   string       `json:"displayName,omitempty"`
	XMLID         string       `json:"xmlId,omitempty"`
	Site          string       `json:"site,omitempty"`
	Article       string       `json:"article,omitempty"`
	VatRate       string       `json:"vatRate,omitempty"`
	Price         float32      `json:"price,omitempty"`
	PurchasePrice float32      `json:"purchasePrice,omitempty"`
	Quantity      float32      `json:"quantity,omitempty"`
	Height        float32      `json:"height,omitempty"`
	Width         float32      `json:"width,omitempty"`
	Length        float32      `json:"length,omitempty"`
	Weight        float32      `json:"weight,omitempty"`
	Stores        []Inventory  `json:"stores,omitempty"`
	Properties    StringMap    `json:"properties,omitempty"`
	Prices        []OfferPrice `json:"prices,omitempty"`
	Images        []string     `json:"images,omitempty"`
	Active        bool         `json:"active,omitempty"`
	Barcode       string       `json:"barcode,omitempty"`
	Unit          *Unit        `json:"unit,omitempty"`
	Product       *Product     `json:"product,omitempty"`
}

// Inventory type.
type Inventory struct {
	PurchasePrice float32 `json:"purchasePrice,omitempty"`
	Quantity      float32 `json:"quantity,omitempty"`
	Store         string  `json:"store,omitempty"`
}

// InventoryUpload type.
type InventoryUpload struct {
	ID         int                    `json:"id,omitempty"`
	ExternalID string                 `json:"externalId,omitempty"`
	XMLID      string                 `json:"xmlId,omitempty"`
	Stores     []InventoryUploadStore `json:"stores,omitempty"`
}

// InventoryUploadStore type.
type InventoryUploadStore struct {
	PurchasePrice float32 `json:"purchasePrice,omitempty"`
	Available     float32 `json:"available,omitempty"`
	Code          string  `json:"code,omitempty"`
}

// OfferPrice type.
type OfferPrice struct {
	Price     float32 `json:"price,omitempty"`
	Ordering  int     `json:"ordering,omitempty"`
	PriceType string  `json:"priceType,omitempty"`
	Currency  string  `json:"currency,omitempty"`
}

// OfferPriceUpload type.
type OfferPriceUpload struct {
	ID         int           `json:"id,omitempty"`
	ExternalID string        `json:"externalId,omitempty"`
	XMLID      string        `json:"xmlId,omitempty"`
	Site       string        `json:"site,omitempty"`
	Prices     []PriceUpload `json:"prices,omitempty"`
}

// PriceUpload type.
type PriceUpload struct {
	Code  string  `json:"code,omitempty"`
	Price float32 `json:"price,omitempty"`
}

// Unit type.
type Unit struct {
	Code    string `json:"code"`
	Name    string `json:"name"`
	Sym     string `json:"sym"`
	Default bool   `json:"default,omitempty"`
	Active  bool   `json:"active,omitempty"`
}

/**
User related types
*/

// User type.
type User struct {
	ID         int         `json:"id,omitempty"`
	FirstName  string      `json:"firstName,omitempty"`
	LastName   string      `json:"lastName,omitempty"`
	Patronymic string      `json:"patronymic,omitempty"`
	CreatedAt  string      `json:"createdAt,omitempty"`
	Active     bool        `json:"active,omitempty"`
	Online     bool        `json:"online,omitempty"`
	Position   string      `json:"position,omitempty"`
	IsAdmin    bool        `json:"isAdmin,omitempty"`
	IsManager  bool        `json:"isManager,omitempty"`
	Email      string      `json:"email,omitempty"`
	Phone      string      `json:"phone,omitempty"`
	Status     string      `json:"status,omitempty"`
	Groups     []UserGroup `json:"groups,omitempty"`
	MGUserID   uint64      `json:"mgUserId,omitempty"`
}

// UserGroup type.
type UserGroup struct {
	Name                  string   `json:"name,omitempty"`
	Code                  string   `json:"code,omitempty"`
	SignatureTemplate     string   `json:"signatureTemplate,omitempty"`
	IsManager             bool     `json:"isManager,omitempty"`
	IsDeliveryMen         bool     `json:"isDeliveryMen,omitempty"`
	DeliveryTypes         []string `json:"deliveryTypes,omitempty"`
	BreakdownOrderTypes   []string `json:"breakdownOrderTypes,omitempty"`
	BreakdownSites        []string `json:"breakdownSites,omitempty"`
	BreakdownOrderMethods []string `json:"breakdownOrderMethods,omitempty"`
	GrantedOrderTypes     []string `json:"grantedOrderTypes,omitempty"`
	GrantedSites          []string `json:"grantedSites,omitempty"`
}

/**
Task related types
*/

// Task type.
type Task struct {
	ID          int       `json:"id,omitempty"`
	PerformerID int       `json:"performerId,omitempty"`
	Text        string    `json:"text,omitempty"`
	Commentary  string    `json:"commentary,omitempty"`
	Datetime    string    `json:"datetime,omitempty"`
	Complete    bool      `json:"complete,omitempty"`
	CreatedAt   string    `json:"createdAt,omitempty"`
	Creator     int       `json:"creator,omitempty"`
	Performer   int       `json:"performer,omitempty"`
	Phone       string    `json:"phone,omitempty"`
	PhoneSite   string    `json:"phoneSite,omitempty"`
	Customer    *Customer `json:"customer,omitempty"`
	Order       *Order    `json:"order,omitempty"`
}

/*
	Notes related types
*/

// Note type.
type Note struct {
	ID        int       `json:"id,omitempty"`
	ManagerID int       `json:"managerId,omitempty"`
	Text      string    `json:"text,omitempty"`
	CreatedAt string    `json:"createdAt,omitempty"`
	Customer  *Customer `json:"customer,omitempty"`
}

/*
	Payments related types
*/

// Payment type.
type Payment struct {
	ID         int     `json:"id,omitempty"`
	ExternalID string  `json:"externalId,omitempty"`
	PaidAt     string  `json:"paidAt,omitempty"`
	Amount     float32 `json:"amount,omitempty"`
	Comment    string  `json:"comment,omitempty"`
	Status     string  `json:"status,omitempty"`
	Type       string  `json:"type,omitempty"`
	Order      *Order  `json:"order,omitempty"`
}

/*
	Segment related types
*/

// Segment type.
type Segment struct {
	ID             int    `json:"id,omitempty"`
	Code           string `json:"code,omitempty"`
	Name           string `json:"name,omitempty"`
	CreatedAt      string `json:"createdAt,omitempty"`
	CustomersCount int    `json:"customersCount,omitempty"`
	IsDynamic      bool   `json:"isDynamic,omitempty"`
	Active         bool   `json:"active,omitempty"`
}

/*
 * Settings related types
 */

// SettingsNode represents an item in settings. All settings nodes contains only string value and update time for now.
type SettingsNode struct {
	Value     string `json:"value"`
	UpdatedAt string `json:"updated_at"`
}

// WorkTime type.
type WorkTime struct {
	DayType        string `json:"day_type"`
	StartTime      string `json:"start_time"`
	EndTime        string `json:"end_time"`
	LunchStartTime string `json:"lunch_start_time"`
	LunchEndTime   string `json:"lunch_end_time"`
}

// NonWorkingDays type.
type NonWorkingDays struct {
	StartDate string `json:"start_date"`
	EndDate   string `json:"end_date"`
}

type SerializedBaseLoyaltyAccount struct {
	PhoneNumber  string        `json:"phoneNumber,omitempty"`
	CardNumber   string        `json:"cardNumber,omitempty"`
	CustomFields []interface{} `json:"customFields,omitempty"`
}

type SerializedCreateLoyaltyAccount struct {
	SerializedBaseLoyaltyAccount
	Customer SerializedEntityCustomer `json:"customer"`
}

type SerializedEditLoyaltyAccount struct {
	SerializedBaseLoyaltyAccount
}

type ChannelSetting struct {
	Site        string `json:"site"`
	OrderType   string `json:"order_type"`
	OrderMethod string `json:"order_method"`
}

type MgOrderCreationSettings struct {
	Channels map[int]ChannelSetting `json:"channels"`
	Default  ChannelSetting         `json:"default"`
}

type MgSettings struct {
	OrderCreation MgOrderCreationSettings `json:"order_creation"`
}

// Settings type. Contains retailCRM configuration.
type Settings struct {
	DefaultCurrency SettingsNode     `json:"default_currency"`
	SystemLanguage  SettingsNode     `json:"system_language"`
	Timezone        SettingsNode     `json:"timezone"`
	MgSettings      MgSettings       `json:"mg"`
	WorkTimes       []WorkTime       `json:"work_times"`
	NonWorkingDays  []NonWorkingDays `json:"non_working_days"`
}

/**
Reference related types
*/

// CostGroup type.
type CostGroup struct {
	Name     string `json:"name,omitempty"`
	Code     string `json:"code,omitempty"`
	Color    string `json:"color,omitempty"`
	Active   bool   `json:"active,omitempty"`
	Ordering int    `json:"ordering,omitempty"`
}

// CostItem type.
type CostItem struct {
	Name            string  `json:"name,omitempty"`
	Code            string  `json:"code,omitempty"`
	Group           string  `json:"group,omitempty"`
	Type            string  `json:"type,omitempty"`
	Active          bool    `json:"active,omitempty"`
	AppliesToOrders bool    `json:"appliesToOrders,omitempty"`
	AppliesToUsers  bool    `json:"appliesToUsers,omitempty"`
	Ordering        int     `json:"ordering,omitempty"`
	Source          *Source `json:"source,omitempty"`
}

// Courier type.
type Courier struct {
	ID          int    `json:"id,omitempty"`
	FirstName   string `json:"firstName,omitempty"`
	LastName    string `json:"lastName,omitempty"`
	Patronymic  string `json:"patronymic,omitempty"`
	Email       string `json:"email,omitempty"`
	Description string `json:"description,omitempty"`
	Active      bool   `json:"active,omitempty"`
	Phone       *Phone `json:"phone,omitempty"`
}

// DeliveryService type.
type DeliveryService struct {
	Name   string `json:"name,omitempty"`
	Code   string `json:"code,omitempty"`
	Active bool   `json:"active,omitempty"`
}

// DeliveryType type.
type DeliveryType struct {
	Name                                 string                `json:"name,omitempty"`
	Code                                 string                `json:"code,omitempty"`
	Active                               bool                  `json:"active,omitempty"`
	DefaultCost                          float32               `json:"defaultCost,omitempty"`
	DefaultNetCost                       float32               `json:"defaultNetCost,omitempty"`
	Description                          string                `json:"description,omitempty"`
	IntegrationCode                      string                `json:"integrationCode,omitempty"`
	VatRate                              string                `json:"vatRate,omitempty"`
	DefaultForCrm                        bool                  `json:"defaultForCrm,omitempty"`
	DeliveryServices                     []string              `json:"deliveryServices,omitempty"`
	PaymentTypes                         []string              `json:"paymentTypes,omitempty"` // Deprecated, use DeliveryPaymentTypes
	DeliveryPaymentTypes                 []DeliveryPaymentType `json:"deliveryPaymentTypes,omitempty"`
	IsDynamicCostCalculation             bool                  `json:"isDynamicCostCalculation,omitempty"`
	IsAutoCostCalculation                bool                  `json:"isAutoCostCalculation,omitempty"`
	IsAutoNetCostCalculation             bool                  `json:"isAutoNetCostCalculation,omitempty"`
	IsCostDependsOnRegionAndWeightAndSum bool                  `json:"isCostDependsOnRegionAndWeightAndSum,omitempty"`
	IsCostDependsOnDateTime              bool                  `json:"isCostDependsOnDateTime,omitempty"`
	Currency                             string                `json:"currency,omitempty"`
	DefaultTariffCode                    string                `json:"defaultTariffCode,omitempty"`
	DefaultTariffType                    string                `json:"defaultTariffType,omitempty"`
	DefaultTariffName                    string                `json:"defaultTariffName,omitempty"`
	Sites                                []string              `json:"sites,omitempty"`

	// Cost settings are returned when IncludeCostSettings is enabled.
	CostCalculationType        string                          `json:"costCalculationType,omitempty"`
	NetCostCalculationType     string                          `json:"netCostCalculationType,omitempty"`
	CODMarkup                  float32                         `json:"codMarkup,omitempty"`
	LimitByRegions             bool                            `json:"limitByRegions,omitempty"`
	RegionWeightCostConditions []DeliveryRegionCostCondition   `json:"regionWeightCostConditions,omitempty"`
	DateTimeCostConditions     []DeliveryDateTimeCostCondition `json:"dateTimeCostConditions,omitempty"`
}

// DeliveryDateTimeCostCondition contains delivery surcharges for days and time ranges.
// Days contains weekday numbers encoded as strings by the API.
type DeliveryDateTimeCostCondition struct {
	Days      []string `json:"days,omitempty"`
	TimeStart string   `json:"timeStart,omitempty"`
	TimeEnd   string   `json:"timeEnd,omitempty"`
	Value     float32  `json:"value,omitempty"`
	NetValue  float32  `json:"netValue,omitempty"`
}

// DeliveryRegionCostCondition contains delivery costs for a region, weight and order sum.
// Optional range bounds retain the distinction between zero and an unset value.
type DeliveryRegionCostCondition struct {
	Country      string   `json:"country,omitempty"`
	Region       string   `json:"region,omitempty"`
	RegionID     int      `json:"regionId,omitempty"`
	City         string   `json:"city,omitempty"`
	CityID       int      `json:"cityId,omitempty"`
	WeightStart  *float32 `json:"weightStart,omitempty"`
	WeightEnd    *float32 `json:"weightEnd,omitempty"`
	SummStart    *float32 `json:"summStart,omitempty"`
	SummEnd      *float32 `json:"summEnd,omitempty"`
	Value        float32  `json:"value,omitempty"`
	NetValue     float32  `json:"netValue,omitempty"`
	NetValueType string   `json:"netValueType,omitempty"`
}

type DeliveryPaymentType struct {
	Code string `json:"code"`
	Cod  bool   `json:"cod,omitempty"`
}

// LegalEntity type.
type LegalEntity struct {
	Code              string `json:"code,omitempty"`
	VatRate           string `json:"vatRate,omitempty"`
	CountryIso        string `json:"countryIso,omitempty"`
	ContragentType    string `json:"contragentType,omitempty"`
	LegalName         string `json:"legalName,omitempty"`
	LegalAddress      string `json:"legalAddress,omitempty"`
	INN               string `json:"INN,omitempty"`
	OKPO              string `json:"OKPO,omitempty"`
	KPP               string `json:"KPP,omitempty"`
	OGRN              string `json:"OGRN,omitempty"`
	OGRNIP            string `json:"OGRNIP,omitempty"`
	CertificateNumber string `json:"certificateNumber,omitempty"`
	CertificateDate   string `json:"certificateDate,omitempty"`
	BIK               string `json:"BIK,omitempty"`
	Bank              string `json:"bank,omitempty"`
	BankAddress       string `json:"bankAddress,omitempty"`
	CorrAccount       string `json:"corrAccount,omitempty"`
	BankAccount       string `json:"bankAccount,omitempty"`
}

type SerializedEntityCustomer struct {
	ID         int    `json:"id,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
}

// OrderMethod type.
type OrderMethod struct {
	Name          string `json:"name,omitempty"`
	Code          string `json:"code,omitempty"`
	Active        bool   `json:"active,omitempty"`
	DefaultForCRM bool   `json:"defaultForCrm,omitempty"`
	DefaultForAPI bool   `json:"defaultForApi,omitempty"`
}

// OrderType type.
type OrderType struct {
	Name          string `json:"name,omitempty"`
	Code          string `json:"code,omitempty"`
	Active        bool   `json:"active,omitempty"`
	DefaultForCRM bool   `json:"defaultForCrm,omitempty"`
	DefaultForAPI bool   `json:"defaultForApi,omitempty"`
	Ordering      int    `json:"ordering"`
}

// PaymentStatus type.
type PaymentStatus struct {
	Name            string   `json:"name,omitempty"`
	Code            string   `json:"code,omitempty"`
	Active          bool     `json:"active,omitempty"`
	DefaultForCRM   bool     `json:"defaultForCrm,omitempty"`
	DefaultForAPI   bool     `json:"defaultForApi,omitempty"`
	PaymentComplete bool     `json:"paymentComplete,omitempty"`
	Description     string   `json:"description,omitempty"`
	Ordering        int      `json:"ordering,omitempty"`
	PaymentTypes    []string `json:"paymentTypes,omitempty"`
}

// PaymentType type.
type PaymentType struct {
	Name            string   `json:"name,omitempty"`
	Code            string   `json:"code,omitempty"`
	Active          bool     `json:"active,omitempty"`
	DefaultForCRM   bool     `json:"defaultForCrm,omitempty"`
	DefaultForAPI   bool     `json:"defaultForApi,omitempty"`
	Description     string   `json:"description,omitempty"`
	DeliveryTypes   []string `json:"deliveryTypes,omitempty"`
	PaymentStatuses []string `json:"paymentStatuses,omitempty"`
}

// PriceType type.
type PriceType struct {
	ID               int               `json:"id,omitempty"`
	Code             string            `json:"code,omitempty"`
	Name             string            `json:"name,omitempty"`
	Active           bool              `json:"active,omitempty"`
	Default          bool              `json:"default,omitempty"`
	Description      string            `json:"description,omitempty"`
	FilterExpression string            `json:"filterExpression,omitempty"`
	Ordering         int               `json:"ordering,omitempty"`
	Groups           []string          `json:"groups,omitempty"`
	Geo              []GeoHierarchyRow `json:"geo,omitempty"`
	Currency         string            `json:"currency,omitempty"`
}

// ProductStatus type.
type ProductStatus struct {
	Name                        string `json:"name,omitempty"`
	Code                        string `json:"code,omitempty"`
	Active                      bool   `json:"active,omitempty"`
	Ordering                    int    `json:"ordering,omitempty"`
	CreatedAt                   string `json:"createdAt,omitempty"`
	CancelStatus                bool   `json:"cancelStatus,omitempty"`
	OrderStatusByProductStatus  string `json:"orderStatusByProductStatus,omitempty"`
	OrderStatusForProductStatus string `json:"orderStatusForProductStatus,omitempty"`
}

// Status type.
type Status struct {
	Name     string `json:"name,omitempty"`
	Code     string `json:"code,omitempty"`
	Active   bool   `json:"active,omitempty"`
	Ordering int    `json:"ordering,omitempty"`
	Group    string `json:"group,omitempty"`
}

// StatusGroup type.
type StatusGroup struct {
	Name     string   `json:"name,omitempty"`
	Code     string   `json:"code,omitempty"`
	Active   bool     `json:"active,omitempty"`
	Ordering int      `json:"ordering,omitempty"`
	Process  bool     `json:"process,omitempty"`
	Statuses []string `json:"statuses,omitempty"`
}

// Site type.
type Site struct {
	ID                int          `json:"id,omitempty"`
	Name              string       `json:"name,omitempty"`
	Code              string       `json:"code,omitempty"`
	URL               string       `json:"url,omitempty"`
	Description       string       `json:"description,omitempty"`
	Phones            string       `json:"phones,omitempty"`
	Zip               string       `json:"zip,omitempty"`
	Address           string       `json:"address,omitempty"`
	CountryIso        string       `json:"countryIso,omitempty"`
	YmlURL            string       `json:"ymlUrl,omitempty"`
	LoadFromYml       bool         `json:"loadFromYml,omitempty"`
	CatalogUpdatedAt  string       `json:"catalogUpdatedAt,omitempty"`
	CatalogLoadingAt  string       `json:"catalogLoadingAt,omitempty"`
	Contragent        *LegalEntity `json:"contragent,omitempty"`
	DefaultForCRM     bool         `json:"defaultForCrm,omitempty"`
	Ordering          int          `json:"ordering,omitempty"`
	IsDemo            bool         `json:"isDemo,omitempty"`
	CatalogID         string       `json:"catalogId,omitempty"`
	IsCatalogMainSite bool         `json:"isCatalogMainSite,omitempty"`
	Currency          string       `json:"currency,omitempty"`
	SenderEmail       string       `json:"senderEmail,omitempty"`
	SenderName        string       `json:"senderName,omitempty"`
	UsedInSimlaweb    bool         `json:"usedInSimlaweb,omitempty"`
}

// Store type.
type Store struct {
	Name          string         `json:"name,omitempty"`
	Code          string         `json:"code,omitempty"`
	ExternalID    string         `json:"externalId,omitempty"`
	Description   string         `json:"description,omitempty"`
	XMLID         string         `json:"xmlId,omitempty"`
	Email         string         `json:"email,omitempty"`
	Type          string         `json:"type,omitempty"`
	InventoryType string         `json:"inventoryType,omitempty"`
	Active        bool           `json:"active,omitempty"`
	Ordering      StringOrNumber `json:"ordering,omitempty"`
	Phone         *Phone         `json:"phone,omitempty"`
	Address       *Address       `json:"address,omitempty"`
	Contact       string         `json:"contact,omitempty"`
	WorkTime      *WorkTimeByDay `json:"workTime,omitempty"`
}

// WorkTimeByDay type.
type WorkTimeByDay struct {
	Monday    []StoreWorkTime `json:"mo,omitempty"`
	Tuesday   []StoreWorkTime `json:"tu,omitempty"`
	Wednesday []StoreWorkTime `json:"we,omitempty"`
	Thursday  []StoreWorkTime `json:"th,omitempty"`
	Friday    []StoreWorkTime `json:"fr,omitempty"`
	Saturday  []StoreWorkTime `json:"sa,omitempty"`
	Sunday    []StoreWorkTime `json:"su,omitempty"`
}

// StoreWorkTime type.
type StoreWorkTime struct {
	StartTime      string `json:"startTime,omitempty"`
	EndTime        string `json:"endTime,omitempty"`
	LunchStartTime string `json:"lunchStartTime,omitempty"`
	LunchEndTime   string `json:"lunchEndTime,omitempty"`
}

// ProductGroup type.
type ProductGroup struct {
	ID               int    `json:"id,omitempty"`
	ParentID         int    `json:"parentId,omitempty"`
	Name             string `json:"name,omitempty"`
	Site             string `json:"site,omitempty"`
	Active           bool   `json:"active,omitempty"`
	Description      string `json:"description,omitempty"`
	ExternalID       string `json:"externalId,omitempty"`
	ParentExternalID string `json:"parentExternalId,omitempty"`
}

// BaseProduct type.
type BaseProduct struct {
	Name         string      `json:"name,omitempty"`
	Type         ProductType `json:"type,omitempty"`
	URL          string      `json:"url,omitempty"`
	Article      string      `json:"article,omitempty"`
	ExternalID   string      `json:"externalId,omitempty"`
	Manufacturer string      `json:"manufacturer,omitempty"`
	Description  string      `json:"description,omitempty"`
	Popular      bool        `json:"popular,omitempty"`
	Stock        bool        `json:"stock,omitempty"`
	Novelty      bool        `json:"novelty,omitempty"`
	Recommended  bool        `json:"recommended,omitempty"`
	Active       bool        `json:"active,omitempty"`
	Markable     bool        `json:"markable,omitempty"`
}

type ProductType string

const (
	RegularProduct ProductType = "product"
	ServiceProduct ProductType = "service"
)

// Product type.
type Product struct {
	BaseProduct
	ID              int            `json:"id,omitempty"`
	Type            ProductType    `json:"type"`
	CatalogID       int            `json:"catalogId,omitempty"`
	MaxPrice        float32        `json:"maxPrice,omitempty"`
	MinPrice        float32        `json:"minPrice,omitempty"`
	ImageURL        string         `json:"imageUrl,omitempty"`
	Quantity        float32        `json:"quantity,omitempty"`
	Offers          []Offer        `json:"offers,omitempty"`
	Properties      StringMap      `json:"properties,omitempty"`
	Options         []interface{}  `json:"options,omitempty"`
	Groups          []ProductGroup `json:"groups,omitempty"`
	UpdatedAt       string         `json:"updatedAt,omitempty"`
	MarkingProvider string         `json:"markingProvider,omitempty"`
}

// ProductEditGroupInput type.
type ProductEditGroupInput struct {
	ID         int `json:"id"`
	ExternalID int `json:"externalId,omitempty"`
}

// ProductCreate type.
type ProductCreate struct {
	BaseProduct
	Groups    []ProductEditGroupInput `json:"groups,omitempty"`
	CatalogID int                     `json:"catalogId,omitempty"`
}

// ProductEdit type.
type ProductEdit struct {
	BaseProduct
	ID        int                     `json:"id,omitempty"`
	CatalogID int                     `json:"catalogId,omitempty"`
	Site      string                  `json:"site,omitempty"`
	Groups    []ProductEditGroupInput `json:"groups,omitempty"`
}

// DeliveryHistoryRecord type.
type DeliveryHistoryRecord struct {
	Code      string `json:"code,omitempty"`
	UpdatedAt string `json:"updatedAt,omitempty"`
	Comment   string `json:"comment,omitempty"`
}

// DeliveryShipment type.
type DeliveryShipment struct {
	IntegrationCode string        `json:"integrationCode,omitempty"`
	ID              int           `json:"id,omitempty"`
	ExternalID      string        `json:"externalId,omitempty"`
	DeliveryType    string        `json:"deliveryType,omitempty"`
	Store           string        `json:"store,omitempty"`
	ManagerID       int           `json:"managerId,omitempty"`
	Status          string        `json:"status,omitempty"`
	Date            string        `json:"date,omitempty"`
	Time            *DeliveryTime `json:"time,omitempty"`
	LunchTime       string        `json:"lunchTime,omitempty"`
	Comment         string        `json:"comment,omitempty"`
	Orders          []Order       `json:"orders,omitempty"`
	ExtraData       StringMap     `json:"extraData,omitempty"`
}

// IntegrationModule type.
type IntegrationModule struct {
	Code               string        `json:"code,omitempty"`
	IntegrationCode    string        `json:"integrationCode,omitempty"`
	Active             *bool         `json:"active,omitempty"`
	Freeze             bool          `json:"freeze,omitempty"`
	Native             bool          `json:"native,omitempty"`
	Name               string        `json:"name,omitempty"`
	Logo               string        `json:"logo,omitempty"`
	ClientID           string        `json:"clientId,omitempty"`
	BaseURL            string        `json:"baseUrl,omitempty"`
	AccountURL         string        `json:"accountUrl,omitempty"`
	AvailableCountries []string      `json:"availableCountries,omitempty"`
	Actions            StringMap     `json:"actions,omitempty"`
	Integrations       *Integrations `json:"integrations,omitempty"`
}

type ScopesRequired struct {
	Scopes []string `json:"scopes"`
}

// Integrations type.
type Integrations struct {
	Telephony      *Telephony      `json:"telephony,omitempty"`
	Delivery       *Delivery       `json:"delivery,omitempty"`
	Store          *Warehouse      `json:"store,omitempty"`
	Recommendation *Recommendation `json:"recommendation,omitempty"`
	Payment        *PaymentModule  `json:"payment,omitempty"`
	EmbedJS        *EmbedJS        `json:"embedJs,omitempty"`
	MgTransport    *MgTransport    `json:"mgTransport,omitempty"`
	MgBot          *MgBot          `json:"mgBot,omitempty"`
}

// Delivery type.
type Delivery struct {
	Description                    string              `json:"description,omitempty"`
	Actions                        StringMap           `json:"actions,omitempty"`
	PayerType                      []string            `json:"payerType,omitempty"`
	PlatePrintLimit                int                 `json:"platePrintLimit,omitempty"`
	RateDeliveryCost               bool                `json:"rateDeliveryCost,omitempty"`
	AllowPackages                  bool                `json:"allowPackages,omitempty"`
	CodAvailable                   bool                `json:"codAvailable,omitempty"`
	SelfShipmentAvailable          bool                `json:"selfShipmentAvailable,omitempty"`
	DuplicateOrderProductSupported bool                `json:"duplicateOrderProductSupported,omitempty"`
	AllowTrackNumber               bool                `json:"allowTrackNumber,omitempty"`
	AvailableCountries             []string            `json:"availableCountries,omitempty"`
	RequiredFields                 []string            `json:"requiredFields,omitempty"`
	StatusList                     []DeliveryStatus    `json:"statusList,omitempty"`
	PlateList                      []Plate             `json:"plateList,omitempty"`
	DeliveryDataFieldList          []DeliveryDataField `json:"deliveryDataFieldList,omitempty"`
	ShipmentDataFieldList          []DeliveryDataField `json:"shipmentDataFieldList,omitempty"`
	Settings                       *DeliverySettings   `json:"settings,omitempty"`
}

// DeliveryStatus type.
type DeliveryStatus struct {
	Code            string `json:"code,omitempty"`
	Name            string `json:"name,omitempty"`
	IsEditable      bool   `json:"isEditable,omitempty"`
	IsError         bool   `json:"isError,omitempty"`
	IsPreprocessing bool   `json:"isPreprocessing,omitempty"`
}

// Plate type.
type Plate struct {
	Type  string `json:"type,omitempty"`
	Code  string `json:"code,omitempty"`
	Label string `json:"label,omitempty"`
}

// DeliveryDataField type.
type DeliveryDataField struct {
	Code            string                    `json:"code,omitempty"`
	Label           string                    `json:"label,omitempty"`
	Hint            string                    `json:"hint,omitempty"`
	Type            string                    `json:"type,omitempty"`
	AutocompleteURL string                    `json:"autocompleteUrl,omitempty"`
	Multiple        bool                      `json:"multiple,omitempty"`
	Choices         []string                  `json:"choices,omitempty"`
	ChoiceList      []DeliveryDataFieldChoice `json:"-"`
	Visible         bool                      `json:"visible,omitempty"`
	Required        bool                      `json:"required,omitempty"`
	AffectsCost     bool                      `json:"affectsCost,omitempty"`
	Editable        bool                      `json:"editable,omitempty"`
}

// DeliveryDataFieldChoice type.
type DeliveryDataFieldChoice struct {
	Value string `json:"value,omitempty"`
	Label string `json:"label,omitempty"`
}

// DeliverySettings type.
type DeliverySettings struct {
	DefaultPayerType  string                          `json:"defaultPayerType,omitempty"`
	CostCalculateBy   string                          `json:"costCalculateBy,omitempty"`
	NullDeclaredValue bool                            `json:"nullDeclaredValue,omitempty"`
	LockedByDefault   bool                            `json:"lockedByDefault,omitempty"`
	PaymentTypes      []DeliverySettingsPaymentType   `json:"paymentTypes,omitempty"`
	ShipmentPoints    []DeliverySettingsShipmentPoint `json:"shipmentPoints,omitempty"`
	Statuses          []DeliverySettingsStatus        `json:"statuses,omitempty"`
	DeliveryExtraData StringMap                       `json:"deliveryExtraData,omitempty"`
	ShipmentExtraData StringMap                       `json:"shipmentExtraData,omitempty"`
}

// DeliverySettingsPaymentType type.
type DeliverySettingsPaymentType struct {
	Code   string `json:"code,omitempty"`
	Active bool   `json:"active,omitempty"`
	Cod    bool   `json:"cod,omitempty"`
}

// DeliverySettingsShipmentPoint type.
type DeliverySettingsShipmentPoint struct {
	Code               string `json:"code,omitempty"`
	ShipmentPointID    string `json:"shipmentPointId,omitempty"`
	ShipmentPointLabel string `json:"shipmentPointLabel,omitempty"`
}

// DeliverySettingsStatus type.
type DeliverySettingsStatus struct {
	Code               string `json:"code,omitempty"`
	TrackingStatusCode string `json:"trackingStatusCode,omitempty"`
}

// Recommendation type.
type Recommendation struct {
	Actions         StringMap            `json:"actions,omitempty"`
	AddDefaultModes bool                 `json:"addDefaultModes,omitempty"`
	Modes           []RecommendationMode `json:"modes,omitempty"`
}

// RecommendationMode type.
type RecommendationMode struct {
	Code  string            `json:"code,omitempty"`
	Names map[string]string `json:"names,omitempty"`
}

// PaymentModule type.
type PaymentModule struct {
	Actions      PaymentModuleActions `json:"actions,omitempty"`
	Currencies   []string             `json:"currencies,omitempty"`
	InvoiceTypes []string             `json:"invoiceTypes,omitempty"`
	Shops        []PaymentModuleShop  `json:"shops,omitempty"`
}

// PaymentModuleActions type.
type PaymentModuleActions struct {
	Create  string `json:"create,omitempty"`
	Approve string `json:"approve,omitempty"`
	Cancel  string `json:"cancel,omitempty"`
	Refund  string `json:"refund,omitempty"`
}

// PaymentModuleShop type.
type PaymentModuleShop struct {
	Code   string `json:"code,omitempty"`
	Name   string `json:"name,omitempty"`
	Active bool   `json:"active,omitempty"`
}

// EmbedJS type.
type EmbedJS struct {
	Entrypoint string        `json:"entrypoint,omitempty"`
	Stylesheet string        `json:"stylesheet,omitempty"`
	Runner     string        `json:"runner,omitempty"`
	Targets    []string      `json:"targets,omitempty"`
	Pages      []EmbedJSPage `json:"pages,omitempty"`
}

// EmbedJSPage type.
type EmbedJSPage struct {
	Code               string                   `json:"code,omitempty"`
	Menu               string                   `json:"menu,omitempty"`
	ParentMenuItemCode string                   `json:"parentMenuItemCode,omitempty"`
	MenuItemOrdering   int                      `json:"menuItemOrdering,omitempty"`
	MenuItemTitle      map[string]string        `json:"menuItemTitle,omitempty"`
	PageHelpLink       string                   `json:"pageHelpLink,omitempty"`
	PageHelpLinks      ConfigurationTranslation `json:"-"`
	IsSettingsMainPage bool                     `json:"isSettingsMainPage,omitempty"`
}

// Telephony type.
type Telephony struct {
	MakeCallURL          string           `json:"makeCallUrl,omitempty"`
	AllowEdit            bool             `json:"allowEdit,omitempty"`
	InputEventSupported  bool             `json:"inputEventSupported,omitempty"`
	OutputEventSupported bool             `json:"outputEventSupported,omitempty"`
	HangupEventSupported bool             `json:"hangupEventSupported,omitempty"`
	ChangeUserStatusURL  string           `json:"changeUserStatusUrl,omitempty"`
	AdditionalCodes      []AdditionalCode `json:"additionalCodes,omitempty"`
	ExternalPhones       []ExternalPhone  `json:"externalPhones,omitempty"`
}

// AdditionalCode type.
type AdditionalCode struct {
	Code   string `json:"code,omitempty"`
	UserID string `json:"userId,omitempty"`
}

// ExternalPhone type.
type ExternalPhone struct {
	SiteCode      string `json:"siteCode,omitempty"`
	ExternalPhone string `json:"externalPhone,omitempty"`
}

// Warehouse type.
type Warehouse struct {
	Actions []Action `json:"actions,omitempty"`
}

// Action type.
type Action struct {
	Code       string   `json:"code,omitempty"`
	URL        string   `json:"url,omitempty"`
	CallPoints []string `json:"callPoints,omitempty"`
}

// MgTransport type.
type MgTransport struct {
	Token        string              `json:"token,omitempty"`
	IsActive     bool                `json:"isActive,omitempty"`
	WebhookURL   string              `json:"webhookUrl,omitempty"`
	RefreshToken bool                `json:"refreshToken,omitempty"`
	Actions      *MgTransportActions `json:"actions,omitempty"`
}

type MgTransportActions struct {
	Visits              string `json:"visits,omitempty"`
	Online              string `json:"online,omitempty"`
	ManualTemplatesSync string `json:"manualTemplatesSync,omitempty"`
}

// MgBot type.
type MgBot struct {
	IsActive     bool   `json:"isActive,omitempty"`
	Logo         string `json:"logo,omitempty"`
	Token        string `json:"token,omitempty"`
	Name         string `json:"name,omitempty"`
	RefreshToken bool   `json:"refreshToken,omitempty"`
}

/**
Cost related types
*/

// CostRecord type.
type CostRecord struct {
	Source   *Source  `json:"source,omitempty"`
	Comment  string   `json:"comment,omitempty"`
	DateFrom string   `json:"dateFrom,omitempty"`
	DateTo   string   `json:"dateTo,omitempty"`
	Summ     float32  `json:"summ,omitempty"`
	CostItem string   `json:"costItem,omitempty"`
	UserID   int      `json:"userId,omitempty"`
	Order    *Order   `json:"order,omitempty"`
	Sites    []string `json:"sites,omitempty"`
}

// Cost type.
type Cost struct {
	Source    *Source  `json:"source,omitempty"`
	ID        int      `json:"id,omitempty"`
	DateFrom  string   `json:"dateFrom,omitempty"`
	DateTo    string   `json:"dateTo,omitempty"`
	Summ      float32  `json:"summ,omitempty"`
	CostItem  string   `json:"costItem,omitempty"`
	Comment   string   `json:"comment,omitempty"`
	CreatedAt string   `json:"createdAt,omitempty"`
	CreatedBy string   `json:"createdBy,omitempty"`
	Order     *Order   `json:"order,omitempty"`
	UserID    int      `json:"userId,omitempty"`
	Sites     []string `json:"sites,omitempty"`
}

// File type.
type File struct {
	ID         int          `json:"id,omitempty"`
	Filename   string       `json:"filename,omitempty"`
	Type       string       `json:"type,omitempty"`
	CreatedAt  string       `json:"createdAt,omitempty"`
	Size       int          `json:"size,omitempty"`
	Attachment []Attachment `json:"attachment,omitempty"`
}

// Attachment type.
type Attachment struct {
	KnowledgeBaseDocument *KnowledgeBaseDocumentReference `json:"knowledgeBaseDocument,omitempty"`
	Customer              *Customer                       `json:"customer,omitempty"`
	Order                 *Order                          `json:"order,omitempty"`
}

// CustomFields type.
type CustomFields struct {
	Name           string `json:"name,omitempty"`
	Code           string `json:"code,omitempty"`
	Required       bool   `json:"required,omitempty"`
	InFilter       bool   `json:"inFilter,omitempty"`
	InList         bool   `json:"inList,omitempty"`
	InGroupActions bool   `json:"inGroupActions,omitempty"`
	Type           string `json:"type,omitempty"`
	Entity         string `json:"entity,omitempty"`
	// Deprecated: Use DefaultTyped instead.
	Default      string      `json:"default,omitempty"`
	Ordering     int         `json:"ordering,omitempty"`
	DisplayArea  string      `json:"displayArea,omitempty"`
	ViewMode     string      `json:"viewMode,omitempty"`
	Dictionary   string      `json:"dictionary,omitempty"`
	DefaultTyped interface{} `json:"default_typed,omitempty"`
}

/**
CustomDictionaries related types
*/

// CustomDictionary type.
type CustomDictionary struct {
	Name     string    `json:"name,omitempty"`
	Code     string    `json:"code,omitempty"`
	Elements []Element `json:"elements,omitempty"`
}

// Element type.
type Element struct {
	Name     string `json:"name,omitempty"`
	Code     string `json:"code,omitempty"`
	Ordering int    `json:"ordering,omitempty"`
}

// Activity struct.
type Activity struct {
	Active bool `json:"active"`
	Freeze bool `json:"freeze"`
}

type ChatCustomerOnline struct {
	LastOnline SystemTime `json:"lastOnline"`
}

type ChatVisitsResponse struct {
	UTM         *ChatUTM      `json:"utm,omitempty"`
	Device      ChatDevice    `json:"device"`
	Country     string        `json:"country"`
	City        string        `json:"city"`
	LastVisit   ChatLastVisit `json:"lastVisit"`
	CountVisits uint          `json:"countVisits"`
}

type ChatLastVisit struct {
	CreatedAt SystemTime        `json:"createdAt"`
	EndedAt   *SystemTime       `json:"endedAt,omitempty"`
	Source    string            `json:"source"`
	Pages     []ChatVisitedPage `json:"pages"`
	Duration  uint              `json:"duration"`
}

type ChatVisitedPage struct {
	DateTime SystemTime `json:"dateTime"`
	Title    string     `json:"title,omitempty"`
	URL      string     `json:"url"`
}

type ChatDevice struct {
	Lang    string `json:"lang"`
	Browser string `json:"browser"`
	OS      string `json:"os"`
}

type ChatUTM struct {
	Source   string `json:"source"`
	Medium   string `json:"medium"`
	Campaign string `json:"campaign"`
}

// Tag struct.
type Tag struct {
	Name     string `json:"name,omitempty"`
	Color    string `json:"color,omitempty"`
	Attached bool   `json:"attached,omitempty"`
}

// BonusOperation struct.
type BonusOperation struct {
	Type           string                  `json:"type,omitempty"`
	CreatedAt      string                  `json:"createdAt,omitempty"`
	Amount         float32                 `json:"amount,omitempty"`
	Order          OperationOrder          `json:"order"`
	Bonus          OperationBonus          `json:"bonus"`
	Event          OperationEvent          `json:"event"`
	LoyaltyAccount OperationLoyaltyAccount `json:"loyaltyAccount"`
	Loyalty        OperationLoyalty        `json:"loyalty"`
}

// OperationOrder struct.
type OperationOrder struct {
	ID         int    `json:"id,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
}

// OperationBonus struct.
type OperationBonus struct {
	ActivationDate string `json:"activationDate,omitempty"`
}

// OperationEvent struct.
type OperationEvent struct {
	ID   int    `json:"id,omitempty"`
	Type string `json:"type,omitempty"`
}

// OperationLoyaltyAccount struct.
type OperationLoyaltyAccount struct {
	ID int `json:"id,omitempty"`
}

// OperationLoyalty struct.
type OperationLoyalty struct {
	ID int `json:"id,omitempty"`
}

// CursorPagination type.
type CursorPagination struct {
	NextCursor string `json:"nextCursor,omitempty"`
}

// DeliveryTypeInfo type.
type DeliveryTypeInfo struct {
	ID   int    `json:"id"`
	Code string `json:"code"`
}

// LoyaltyAccount type.
type LoyaltyAccount struct {
	Active           bool           `json:"active"`
	ID               int            `json:"id"`
	PhoneNumber      string         `json:"phoneNumber,omitempty"`
	CardNumber       string         `json:"cardNumber,omitempty"`
	Amount           float64        `json:"amount,omitempty"`
	LoyaltyLevel     LoyaltyLevel   `json:"level,omitempty"`
	CreatedAt        string         `json:"createdAt,omitempty"`
	ActivatedAt      string         `json:"activatedAt,omitempty"`
	ConfirmedPhoneAt string         `json:"confirmedPhoneAt,omitempty"`
	LastCheckID      string         `json:"lastCheckId,omitempty"`
	CustomFields     CustomFieldMap `json:"customFields,omitempty"`
	Loyalty          Loyalty        `json:"loyalty,omitempty"`
	Customer         Customer       `json:"customer,omitempty"`
	Status           string         `json:"status,omitempty"`
	OrderSum         float64        `json:"orderSum,omitempty"`
	NextLevelSum     float64        `json:"nextLevelSum,omitempty"`
}

// Loyalty type.
type Loyalty struct {
	ID                     int            `json:"id"`
	LoyaltyLevels          []LoyaltyLevel `json:"levels,omitempty"`
	Active                 bool           `json:"active,omitempty"`
	Blocked                bool           `json:"blocked,omitempty"`
	Name                   string         `json:"name,omitempty"`
	ConfirmSmsCharge       bool           `json:"confirmSmsCharge,omitempty"`
	ConfirmSmsRegistration bool           `json:"confirmSmsRegistration,omitempty"`
	CreatedAt              string         `json:"createdAt,omitempty"`
	ActivatedAt            string         `json:"activatedAt,omitempty"`
	DeactivatedAt          string         `json:"deactivatedAt,omitempty"`
	BlockedAt              string         `json:"blockedAt,omitempty"`
	Currency               string         `json:"currency,omitempty"`
}

// LoyaltyLevel type.
type LoyaltyLevel struct {
	ID                 int     `json:"id"`
	Name               string  `json:"name"`
	Type               string  `json:"type,omitempty"`
	Sum                float64 `json:"sum,omitempty"`
	PrivilegeSize      float64 `json:"privilegeSize,omitempty"`
	PrivilegeSizePromo float64 `json:"privilegeSizePromo,omitempty"`
}

type SmsVerification struct {
	CreatedAt  string `json:"createdAt"`
	ExpiredAt  string `json:"expiredAt"`
	VerifiedAt string `json:"verifiedAt"`
	CheckID    string `json:"checkId"`
	ActionType string `json:"actionType"`
}

type LoyaltyBonus struct {
	Amount         float32 `json:"amount"`
	ActivationDate string  `json:"activationDate"`
	ExpiredDate    string  `json:"expiredDate,omitempty"`
}

type BonusDetail struct {
	Date   string  `json:"date"`
	Amount float32 `json:"amount"`
}

type SerializedLoyaltyOrder struct {
	BonusesCreditTotal      float32              `json:"bonusesCreditTotal,omitempty"`
	BonusesChargeTotal      float32              `json:"bonusesChargeTotal,omitempty"`
	PrivilegeType           string               `json:"privilegeType,omitempty"`
	TotalSumm               float64              `json:"totalSumm,omitempty"`
	PersonalDiscountPercent float32              `json:"personalDiscountPercent,omitempty"`
	LoyaltyAccount          LoyaltyAccount       `json:"loyaltyAccount"`
	LoyaltyEventDiscount    LoyaltyEventDiscount `json:"loyaltyEventDiscount,omitempty"`
	Customer                Customer             `json:"customer"`
	Delivery                Delivery             `json:"delivery,omitempty"`
	Site                    string               `json:"site,omitempty"`
	Items                   []LoyaltyItems       `json:"items,omitempty"`
	Currency                string               `json:"currency,omitempty"`
}

type LoyaltyEventDiscount struct {
	ID int `json:"id"`
}

type LoyaltyItems struct {
	BonusesChargeTotal float32                 `json:"bonusesChargeTotal,omitempty"`
	BonusesCreditTotal float32                 `json:"bonusesCreditTotal,omitempty"`
	ID                 int                     `json:"id,omitempty"`
	ExternalIds        []CodeValueModel        `json:"externalIds,omitempty"`
	PriceType          PriceType               `json:"priceType,omitempty"`
	InitialPrice       float32                 `json:"initialPrice,omitempty"`
	Discounts          []AbstractDiscount      `json:"discounts,omitempty"`
	Prices             []OrderProductPriceItem `json:"prices,omitempty"`
	VatRate            string                  `json:"vatRate,omitempty"`
	CreatedAt          string                  `json:"createdAt"`
	Quantity           float32                 `json:"quantity"`
	Offer              Offer                   `json:"offer,omitempty"`
}

type CodeValueModel struct {
	Code  string `json:"code"`
	Value string `json:"value,omitempty"`
}

type AbstractDiscount struct {
	Type   string  `json:"type"`
	Amount float32 `json:"amount"`
}

type OrderProductPriceItem struct {
	Price    float64 `json:"price"`
	Quantity float32 `json:"quantity"`
}

type LoyaltyCalculation struct {
	PrivilegeType        string               `json:"privilegeType"`
	Discount             float32              `json:"discount"`
	CreditBonuses        float32              `json:"creditBonuses"`
	LoyaltyEventDiscount LoyaltyEventDiscount `json:"loyaltyEventDiscount,omitempty"`
	MaxChargeBonuses     float32              `json:"maxChargeBonuses,omitempty"`
	Maximum              *bool                `json:"maximum,omitempty"`
	Loyalty              SerializedLoyalty    `json:"loyalty,omitempty"`
}

type SerializedLoyalty struct {
	Name       string  `json:"name"`
	ChargeRate float32 `json:"chargeRate"`
}

type ExternalID struct {
	ExternalID string `json:"externalId,omitempty"`
}

type UserGroupType string
type NotificationType string

type MGChannel struct {
	Type               string `json:"type"`
	Name               string `json:"name"`
	ID                 int    `json:"id"`
	ExternalID         int    `json:"externalId"`
	AllowedSendByPhone bool   `json:"allowedSendByPhone"`
	Active             bool   `json:"active"`
}

type MGChannelTemplate struct {
	Channel             *MGChannel       `json:"channel,omitempty"`
	Header              *Header          `json:"header"`
	Lang                string           `json:"lang"`
	Category            string           `json:"category"`
	Code                string           `json:"code,omitempty"`
	Name                string           `json:"name"`
	Namespace           string           `json:"namespace,omitempty"`
	Footer              string           `json:"footer,omitempty"`
	VerificationStatus  string           `json:"verificationStatus,omitempty"`
	BodyTemplate        TemplateItemList `json:"template"`
	Buttons             []Button         `json:"buttons,omitempty"`
	BodyTemplateExample []string         `json:"templateExample"`
	ID                  int              `json:"id,omitempty"`
	ExternalID          int              `json:"externalId,omitempty"`
	MGChannelID         int              `json:"mgChannelId"`
	Active              bool             `json:"active"`
}

type SerializedRelationOffer struct {
	ID         int    `json:"id,omitempty"`
	ExternalID string `json:"externalId,omitempty"`
	XMLID      string `json:"xmlId,omitempty"`
}
