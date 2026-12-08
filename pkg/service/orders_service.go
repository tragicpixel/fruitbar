package service

import (
	"github.com/tragicpixel/fruitbar/pkg/driver"
	pgdriver "github.com/tragicpixel/fruitbar/pkg/driver/postgres"
	"github.com/tragicpixel/fruitbar/pkg/handler"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/utils/cors"

	"github.com/tragicpixel/fruitbar/pkg/utils/log"

	"errors"
	"fmt"
	"net/http"

	"github.com/gorilla/mux"
)

// OrdersService holds all the pieces necessary to run the data entry service for the fruitbar application.
type OrdersService struct {
	Router          *mux.Router
	Handler         *handler.Order
	UserHandler     *handler.User
	DB              *driver.DB
	Port            int
	SalesTaxPercent float64
}

type OrdersServiceConfig struct {
	DatabaseConnection *pgdriver.PostgresConnectionConfig
	Port               int
	SalesTaxPercent    float64
}

const (
	ordersAPIBaseRoute               = "/orders"
	ordersCreateAPIRoute             = ordersAPIBaseRoute
	ordersReadAPIRoute               = ordersAPIBaseRoute
	ordersUpdateAPIRoute             = ordersAPIBaseRoute
	ordersDeleteAPIRoute             = ordersAPIBaseRoute
	ordersPageMaxRecordLimitAPIRoute = ordersAPIBaseRoute + "/page-max-record-limit"
	ordersHealthAPIRoute             = ordersAPIBaseRoute + "/health"
)

func (s *OrdersService) getOrdersEndpointOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Orders Options",
		AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete},
	}
}
func (s *OrdersService) getCreateAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Create Order",
		AllowedMethods: []string{http.MethodPost},
	}
}
func (s *OrdersService) getReadAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Read Order",
		AllowedMethods: []string{http.MethodGet},
	}
}
func (s *OrdersService) getUpdateAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Update Order",
		AllowedMethods: []string{http.MethodPut},
	}
}
func (s *OrdersService) getDeleteAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Delete Order",
		AllowedMethods: []string{http.MethodDelete},
	}
}
func (s *OrdersService) getPageMaxRecordLimitAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Page Max Record Limit",
		AllowedMethods: []string{http.MethodGet, http.MethodOptions},
	}
}
func (s *OrdersService) getHealthCheckAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Health Check",
		AllowedMethods: []string{http.MethodGet, http.MethodOptions},
	}
}

func (s *OrdersService) getCreateAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getCreateAPIOptions(), s.UserHandler.IsAuthorized(s.Handler.CreateOrder))
}
func (s *OrdersService) getReadAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getReadAPIOptions(), s.UserHandler.IsAuthorized(s.Handler.GetOrders))
}
func (s *OrdersService) getUpdateAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getUpdateAPIOptions(), s.UserHandler.IsAuthorized(s.Handler.UpdateOrder))
}
func (s *OrdersService) getDeleteAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getDeleteAPIOptions(), s.UserHandler.IsAuthorized(s.Handler.DeleteOrder))
}
func (s *OrdersService) getPageMaxRecordLimitAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getPageMaxRecordLimitAPIOptions(), s.Handler.GetPageMaxRecordLimit)
}
func (s *OrdersService) getHealthCheckAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getHealthCheckAPIOptions(), s.CheckHealth)
}

// NewOrdersService creates a new instance of a data entry service.
// Returns nil on error.
func NewOrdersService(config *OrdersServiceConfig) (*OrdersService, error) {
	s := OrdersService{}

	db, err := pgdriver.OpenConnection(config.DatabaseConnection)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to the orders service database: %s", err.Error())
	}

	s.DB = db
	err = setupOrdersServiceDB(s.DB, true)
	if err != nil {
		return nil, fmt.Errorf("failed to set up the orders service database: %s", err.Error())
	}

	s.Handler = handler.NewOrderHandler(db, config.SalesTaxPercent)
	s.UserHandler = handler.NewUserHandler(db)
	s.Router = s.NewOrdersServiceRouter(db)
	s.Port = config.Port
	s.SalesTaxPercent = config.SalesTaxPercent

	return &s, nil
}

// NewOrdersServiceRouter creates and returns a new http router for the data entry service.
func (s *OrdersService) NewOrdersServiceRouter(db *driver.DB) *mux.Router {
	r := mux.NewRouter()
	r.Use(requestDeadline)

	r.HandleFunc(ordersAPIBaseRoute, cors.SendPreflightHeaders(s.getOrdersEndpointOptions(), nil)).Methods(http.MethodOptions)
	r.HandleFunc(ordersCreateAPIRoute, s.getCreateAPIHandler()).Methods(s.getCreateAPIOptions().AllowedMethods...)
	r.HandleFunc(ordersReadAPIRoute, s.getReadAPIHandler()).Methods(s.getReadAPIOptions().AllowedMethods...)
	r.HandleFunc(ordersUpdateAPIRoute, s.getUpdateAPIHandler()).Methods(s.getUpdateAPIOptions().AllowedMethods...)
	r.HandleFunc(ordersDeleteAPIRoute, s.getDeleteAPIHandler()).Methods(s.getDeleteAPIOptions().AllowedMethods...)
	r.HandleFunc(ordersPageMaxRecordLimitAPIRoute, s.getPageMaxRecordLimitAPIHandler()).Methods(s.getPageMaxRecordLimitAPIOptions().AllowedMethods...)
	r.HandleFunc(ordersHealthAPIRoute, s.getHealthCheckAPIHandler()).Methods(s.getHealthCheckAPIOptions().AllowedMethods...)

	return r
}

// CheckHealth reports database readiness.
func (s *OrdersService) CheckHealth(w http.ResponseWriter, r *http.Request) {
	checkHealth(s.DB, w, r)
}

// SetupOrdersServiceDB checks that the database schema is ready for the authentication service.
// The init argument is retained for compatibility; runtime startup never changes the schema.
func setupOrdersServiceDB(db *driver.DB, init bool) error {
	log.Info("Setting up the orders service database...")
	err := pgdriver.SetupTables(db, &models.Order{}, init)
	if err != nil {
		msg := "failed to set up the Orders model table" + err.Error()
		log.Error(msg)
		return errors.New(msg)
	}
	err = pgdriver.SetupTables(db, &models.Item{}, init)
	if err != nil {
		msg := "failed to set up the Items model table" + err.Error()
		log.Error(msg)
		return errors.New(msg)
	}
	if err := pgdriver.SetupTables(db, &models.OrderCreation{}, init); err != nil {
		return fmt.Errorf("failed to set up the order creation ledger: %w", err)
	}
	log.Info("Successfully set up the database for the orders service")
	return nil
}
