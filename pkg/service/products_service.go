package service

import (
	"github.com/tragicpixel/fruitbar/pkg/driver"
	pgdriver "github.com/tragicpixel/fruitbar/pkg/driver/postgres"
	"github.com/tragicpixel/fruitbar/pkg/handler"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/models/roles"
	"github.com/tragicpixel/fruitbar/pkg/utils/cors"

	"github.com/tragicpixel/fruitbar/pkg/utils/log"

	"errors"
	"fmt"
	"net/http"

	"github.com/gorilla/mux"
)

// ProductsService holds all the pieces necessary to run the product listing service for the fruitbar application.
type ProductsService struct {
	Router      *mux.Router
	Handler     *handler.Product
	UserHandler *handler.User
	DB          *driver.DB
	Port        int
}

type ProductsServiceConfig struct {
	DatabaseConnection *pgdriver.PostgresConnectionConfig
	Port               int
}

const (
	productsAPIBaseRoute               = "/products"
	productsCreateAPIRoute             = productsAPIBaseRoute
	productsReadAPIRoute               = productsAPIBaseRoute
	productsUpdateAPIRoute             = productsAPIBaseRoute
	productsDeleteAPIRoute             = productsAPIBaseRoute
	productsPageMaxRecordLimitAPIRoute = productsAPIBaseRoute + "/page-max-record-limit"
	productsHealthAPIRoute             = productsAPIBaseRoute + "/health"
)

func (s *ProductsService) getProductsEndpointOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Products Options",
		AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete},
	}
}
func (s *ProductsService) getCreateAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Create Product",
		AllowedMethods: []string{http.MethodPost},
	}
}
func (s *ProductsService) getReadAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Read Product",
		AllowedMethods: []string{http.MethodGet},
	}
}
func (s *ProductsService) getUpdateAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Update Product",
		AllowedMethods: []string{http.MethodPut},
	}
}
func (s *ProductsService) getDeleteAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Delete Product",
		AllowedMethods: []string{http.MethodDelete},
	}
}
func (s *ProductsService) getPageMaxRecordLimitAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Page Max Record Limit",
		AllowedMethods: []string{http.MethodGet, http.MethodOptions},
	}
}
func (s *ProductsService) getHealthCheckAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Health Check",
		AllowedMethods: []string{http.MethodGet, http.MethodOptions},
	}
}

func (s *ProductsService) getCreateAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getCreateAPIOptions(), s.UserHandler.IsAuthorized(s.UserHandler.HasRole(s.Handler.CreateProduct, roles.Admin)))
}
func (s *ProductsService) getReadAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getReadAPIOptions(), s.UserHandler.IsAuthorized(s.Handler.GetProducts))
}
func (s *ProductsService) getUpdateAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getUpdateAPIOptions(), s.UserHandler.IsAuthorized(s.UserHandler.HasRole(s.Handler.UpdateProduct, roles.Admin)))
}
func (s *ProductsService) getDeleteAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getDeleteAPIOptions(), s.UserHandler.IsAuthorized(s.UserHandler.HasRole(s.Handler.DeleteProduct, roles.Admin)))
}
func (s *ProductsService) getPageMaxRecordLimitAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getPageMaxRecordLimitAPIOptions(), s.Handler.GetPageMaxRecordLimit)
}
func (s *ProductsService) getHealthCheckAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getHealthCheckAPIOptions(), s.CheckHealth)
}

// NewProductsService creates a new instance of a product listing service.
// Returns nil on error.
func NewProductsService(config *ProductsServiceConfig) (*ProductsService, error) {
	s := ProductsService{}

	db, err := pgdriver.OpenConnection(config.DatabaseConnection)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to the products service database: %s", err.Error())
	}

	s.DB = db
	err = setupProductsServiceDB(s.DB, true)
	if err != nil {
		return nil, fmt.Errorf("failed to set up the products service database: %s", err.Error())
	}

	s.Handler = handler.NewProductHandler(db)
	s.UserHandler = handler.NewUserHandler(db)
	s.Router = s.NewProductsServiceRouter(db)
	s.Port = config.Port

	return &s, nil
}

// NewProductsServiceRouter creates and returns a new http router for the product listing service.
func (s *ProductsService) NewProductsServiceRouter(db *driver.DB) *mux.Router {
	r := mux.NewRouter()
	r.Use(requestDeadline)

	r.HandleFunc(productsAPIBaseRoute, cors.SendPreflightHeaders(s.getProductsEndpointOptions(), nil)).Methods(http.MethodOptions)
	r.HandleFunc(productsCreateAPIRoute, s.getCreateAPIHandler()).Methods(s.getCreateAPIOptions().AllowedMethods...)
	r.HandleFunc(productsReadAPIRoute, s.getReadAPIHandler()).Methods(s.getReadAPIOptions().AllowedMethods...)
	r.HandleFunc(productsUpdateAPIRoute, s.getUpdateAPIHandler()).Methods(s.getUpdateAPIOptions().AllowedMethods...)
	r.HandleFunc(productsDeleteAPIRoute, s.getDeleteAPIHandler()).Methods(s.getDeleteAPIOptions().AllowedMethods...)
	r.HandleFunc(productsPageMaxRecordLimitAPIRoute, s.getPageMaxRecordLimitAPIHandler()).Methods(s.getPageMaxRecordLimitAPIOptions().AllowedMethods...)
	r.HandleFunc(productsHealthAPIRoute, s.getHealthCheckAPIHandler()).Methods(s.getHealthCheckAPIOptions().AllowedMethods...)

	return r
}

// CheckHealth reports database readiness.
func (s *ProductsService) CheckHealth(w http.ResponseWriter, r *http.Request) {
	checkHealth(s.DB, w, r)
}

// SetupOrdersServiceDB checks that the database schema is ready for the authentication service.
// The init argument is retained for compatibility; runtime startup never changes the schema.
func setupProductsServiceDB(db *driver.DB, init bool) error {
	log.Info("Setting up the products service database...")
	err := pgdriver.SetupTables(db, &models.Product{}, init)
	if err != nil {
		msg := "failed to set up the Product model table" + err.Error()
		log.Error(msg)
		return errors.New(msg)
	}
	log.Info("Successfully set up the database for the products service")
	return nil
}
