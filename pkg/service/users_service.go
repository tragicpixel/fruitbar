package service

import (
	"errors"
	"fmt"
	"net/http"

	"github.com/gorilla/mux"
	"github.com/tragicpixel/fruitbar/pkg/driver"
	pgdriver "github.com/tragicpixel/fruitbar/pkg/driver/postgres"
	"github.com/tragicpixel/fruitbar/pkg/handler"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/models/roles"
	"github.com/tragicpixel/fruitbar/pkg/utils/cors"

	"github.com/tragicpixel/fruitbar/pkg/utils/log"
)

// UsersService holds all the pieces necessary to run the authentication service for the fruitbar application.
type UsersService struct {
	Router  *mux.Router
	Handler *handler.User
	DB      *driver.DB
	Port    int
}

type UsersServiceConfig struct {
	DatabaseConnection *pgdriver.PostgresConnectionConfig
	Port               int
}

const (
	usersAPIBaseRoute               = "/users"
	usersCreateAPIRoute             = usersAPIBaseRoute
	usersReadAPIRoute               = usersAPIBaseRoute
	usersUpdateAPIRoute             = usersAPIBaseRoute
	usersDeleteAPIRoute             = usersAPIBaseRoute
	usersLoginAPIRoute              = usersAPIBaseRoute + "/login"
	usersAccountsAPIRoute           = usersAPIBaseRoute + "/accounts"
	usersPasswordFormatAPIRoute     = usersAPIBaseRoute + "/password-format"
	usersListRolesAPIRoute          = usersAPIBaseRoute + "/list-roles"
	usersPageMaxRecordLimitAPIRoute = usersAPIBaseRoute + "/page-max-record-limit"
	usersHealthAPIRoute             = usersAPIBaseRoute + "/health"
)

func (s *UsersService) getUsersEndpointOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Users Options",
		AllowedMethods: []string{http.MethodGet, http.MethodPost, http.MethodPut, http.MethodDelete},
	}
}
func (s *UsersService) getCreateAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Create User",
		AllowedMethods: []string{http.MethodPost},
	}
}
func (s *UsersService) getReadAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Read User",
		AllowedMethods: []string{http.MethodGet},
	}
}
func (s *UsersService) getAccountsAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Account Lookup",
		AllowedMethods: []string{http.MethodGet, http.MethodOptions},
	}
}
func (s *UsersService) getUpdateAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Update User",
		AllowedMethods: []string{http.MethodPut},
	}
}
func (s *UsersService) getDeleteAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Delete User",
		AllowedMethods: []string{http.MethodDelete},
	}
}
func (s *UsersService) getLoginAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Login User",
		AllowedMethods: []string{http.MethodPost, http.MethodOptions},
	}
}
func (s *UsersService) getPasswordFormatAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Password Format",
		AllowedMethods: []string{http.MethodGet, http.MethodOptions},
	}
}
func (s *UsersService) getListRolesAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "List Roles",
		AllowedMethods: []string{http.MethodGet, http.MethodOptions},
	}
}
func (s *UsersService) getPageMaxRecordLimitAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Page Max Record Limit",
		AllowedMethods: []string{http.MethodGet, http.MethodOptions},
	}
}
func (s *UsersService) getHealthCheckAPIOptions() cors.Options {
	return cors.Options{
		AllowedURL:     UI_URL,
		APIName:        "Health Check",
		AllowedMethods: []string{http.MethodGet, http.MethodOptions},
	}
}

func (s *UsersService) getCreateAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getCreateAPIOptions(), s.Handler.IsAuthorized(s.Handler.HasRole(s.Handler.CreateUser, roles.Admin)))
}
func (s *UsersService) getReadAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getReadAPIOptions(), s.Handler.IsAuthorized(s.Handler.GetUsers))
}
func (s *UsersService) getAccountsAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getAccountsAPIOptions(), s.Handler.IsAuthorized(s.Handler.GetAccounts))
}
func (s *UsersService) getUpdateAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getUpdateAPIOptions(), s.Handler.IsAuthorized(s.Handler.HasRole(s.Handler.UpdateUser, roles.Admin)))
}
func (s *UsersService) getDeleteAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getDeleteAPIOptions(), s.Handler.IsAuthorized(s.Handler.HasRole(s.Handler.DeleteUser, roles.Admin)))
}
func (s *UsersService) getLoginAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getLoginAPIOptions(), s.Handler.Login)
}
func (s *UsersService) getPasswordFormatAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getPasswordFormatAPIOptions(), s.Handler.GetPasswordFormatMessage)
}
func (s *UsersService) getListRolesAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getListRolesAPIOptions(), s.Handler.GetRolesList)
}
func (s *UsersService) getPageMaxRecordLimitAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getPageMaxRecordLimitAPIOptions(), s.Handler.GetPageMaxRecordLimit)
}
func (s *UsersService) getHealthCheckAPIHandler() func(http.ResponseWriter, *http.Request) {
	return cors.SendPreflightHeaders(s.getHealthCheckAPIOptions(), s.CheckHealth)
}

// NewUsersService creates a new instance of a users service.
// Returns nil on error.
func NewUsersService(config *UsersServiceConfig) (*UsersService, error) {
	s := UsersService{}

	// sqldb is service name of postgres container in docker-compose
	db, err := pgdriver.OpenConnection(config.DatabaseConnection)
	if err != nil {
		return nil, fmt.Errorf("failed to connect to the user service database: %s", err.Error())
	}

	s.DB = db
	err = SetupUsersServiceDB(s.DB, true)
	if err != nil {
		return nil, fmt.Errorf("failed to set up the user service database: %s", err.Error())
	}

	s.Handler = handler.NewUserHandler(db)
	s.Router = s.NewUsersServiceRouter(db)
	s.Port = config.Port

	return &s, nil
}

// NewUsersServiceRouter creates and returns a new http router for the users service.
func (s *UsersService) NewUsersServiceRouter(db *driver.DB) *mux.Router {
	r := mux.NewRouter()
	r.Use(requestDeadline)

	r.HandleFunc(usersAPIBaseRoute, cors.SendPreflightHeaders(s.getUsersEndpointOptions(), nil)).Methods(http.MethodOptions)
	r.HandleFunc(usersLoginAPIRoute, s.getLoginAPIHandler()).Methods(s.getLoginAPIOptions().AllowedMethods...)
	r.HandleFunc(usersCreateAPIRoute, s.getCreateAPIHandler()).Methods(s.getCreateAPIOptions().AllowedMethods...)
	r.HandleFunc(usersReadAPIRoute, s.getReadAPIHandler()).Methods(s.getReadAPIOptions().AllowedMethods...)
	r.HandleFunc(usersAccountsAPIRoute, s.getAccountsAPIHandler()).Methods(s.getAccountsAPIOptions().AllowedMethods...)
	r.HandleFunc(usersUpdateAPIRoute, s.getUpdateAPIHandler()).Methods(s.getUpdateAPIOptions().AllowedMethods...)
	r.HandleFunc(usersDeleteAPIRoute, s.getDeleteAPIHandler()).Methods(s.getDeleteAPIOptions().AllowedMethods...)
	r.HandleFunc(usersPasswordFormatAPIRoute, s.getPasswordFormatAPIHandler()).Methods(s.getPasswordFormatAPIOptions().AllowedMethods...)
	r.HandleFunc(usersListRolesAPIRoute, s.getListRolesAPIHandler()).Methods(s.getListRolesAPIOptions().AllowedMethods...)
	r.HandleFunc(usersPageMaxRecordLimitAPIRoute, s.getPageMaxRecordLimitAPIHandler()).Methods(s.getPageMaxRecordLimitAPIOptions().AllowedMethods...)
	r.HandleFunc(usersHealthAPIRoute, s.getHealthCheckAPIHandler()).Methods(s.getHealthCheckAPIOptions().AllowedMethods...)

	return r
}

// SetupUsersServiceDB checks that the database schema is ready for the authentication service.
// The init argument is retained for compatibility; runtime startup never changes the schema.
func SetupUsersServiceDB(db *driver.DB, init bool) error {
	log.Info("Setting up the users service database...")
	err := pgdriver.SetupTables(db, &models.User{}, init)
	if err != nil {
		log.Error("failed to set up the User model table" + err.Error())
		return errors.New("failed to set up the User model table: " + err.Error())
	}
	log.Info("Successfully set up the database for the users service")
	return nil
}

// CheckHealth reports database readiness.
func (s *UsersService) CheckHealth(w http.ResponseWriter, r *http.Request) {
	checkHealth(s.DB, w, r)
}
