package handler

import (
	"errors"
	"fmt"
	"net/http"
	"strings"

	"github.com/tragicpixel/fruitbar/pkg/driver"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/models/roles"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	jwtrepo "github.com/tragicpixel/fruitbar/pkg/repository/jwt"
	userrepo "github.com/tragicpixel/fruitbar/pkg/repository/user"
	"github.com/tragicpixel/fruitbar/pkg/utils"
	httputils "github.com/tragicpixel/fruitbar/pkg/utils/http"
	"github.com/tragicpixel/fruitbar/pkg/utils/json"
	jwtutils "github.com/tragicpixel/fruitbar/pkg/utils/jwt"
	"github.com/tragicpixel/fruitbar/pkg/utils/log"
	"gorm.io/gorm"
)

type User struct {
	repo    repository.User
	jwtRepo repository.Jwt
}

func NewUserHandler(db *driver.DB) *User {
	return &User{repo: userrepo.NewPostgresUserRepo(db.Postgres), jwtRepo: jwtrepo.NewJWTRepository()}
}

// Explicit input fields prevent clients from changing timestamps or database metadata.
type userWriteRequest struct {
	ID       uint   `json:"id"`
	Version  int64  `json:"version"`
	Name     string `json:"name"`
	Password string `json:"password"`
	Role     string `json:"role"`
}

func readUserRequest(w http.ResponseWriter, r *http.Request) (*models.User, bool) {
	var input userWriteRequest
	response := json.DecodeAndGetErrorResponse(w, r, &input, json.MAX_CREATE_REQUEST_SIZE_IN_BYTES)
	if response.Error != nil {
		json.WriteErrorResponse(w, response.Error.Code, response.Error.Message)
		return nil, false
	}
	return &models.User{Model: gorm.Model{ID: input.ID}, Version: input.Version, Name: strings.TrimSpace(input.Name), Password: input.Password, Role: input.Role}, true
}

func (h *User) requireAdmin(w http.ResponseWriter, r *http.Request) *models.JwtClaim {
	claims, err := jwtutils.GetTokenClaims(r, h.jwtRepo)
	if err != nil {
		json.WriteErrorResponse(w, http.StatusUnauthorized, "Authentication required")
		return nil
	}
	if claims.UserRole != roles.Admin {
		json.WriteErrorResponse(w, http.StatusForbidden, "Administrator access required")
		return nil
	}
	return claims
}

func writeUserRepoError(w http.ResponseWriter, r *http.Request, err error) {
	if writeContextError(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, repository.ErrConflict):
		json.WriteEditConflict(w)
	case errors.Is(err, gorm.ErrRecordNotFound):
		json.WriteErrorResponse(w, http.StatusNotFound, "User not found")
	case errors.Is(err, userrepo.ErrUsernameExists), errors.Is(err, userrepo.ErrUserHasOrders):
		json.WriteErrorResponse(w, http.StatusConflict, err.Error())
	default:
		// Database errors can contain query parameters; never log credential-bearing errors.
		log.Error("User repository operation failed")
		json.WriteErrorResponse(w, http.StatusInternalServerError, "User operation failed")
	}
}

func (h *User) CreateUser(w http.ResponseWriter, r *http.Request) {
	if h.requireAdmin(w, r) == nil {
		return
	}
	user, ok := readUserRequest(w, r)
	if !ok {
		return
	}
	if user.ID != 0 {
		json.WriteErrorResponse(w, http.StatusBadRequest, "id must be omitted when creating a user")
		return
	}
	if err := user.IsValid(); err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	existing, err := h.repo.GetByUsername(r.Context(), user.Name)
	if writeContextError(w, r, err) {
		return
	}
	if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		writeUserRepoError(w, r, err)
		return
	}
	if existing != nil {
		writeUserRepoError(w, r, userrepo.ErrUsernameExists)
		return
	}
	if err := h.repo.HashPassword(user, user.Password); err != nil {
		writeUserRepoError(w, r, err)
		return
	}
	if writeContextError(w, r, r.Context().Err()) {
		return
	}
	id, err := h.repo.Create(r.Context(), user)
	if err != nil {
		writeUserRepoError(w, r, err)
		return
	}
	persisted, err := h.repo.GetByID(r.Context(), id)
	if err != nil {
		writeUserRepoError(w, r, err)
		return
	}
	json.WriteResponse(w, http.StatusCreated, json.Response{Data: []*models.User{persisted}})
}

func (h *User) GetUsers(w http.ResponseWriter, r *http.Request) {
	if h.requireAdmin(w, r) == nil {
		return
	}
	if r.URL.Query().Has(idParam) {
		id, err := httputils.GetQueryParamAsUint(r, idParam)
		if err != nil || id == 0 {
			json.WriteErrorResponse(w, http.StatusBadRequest, "id must be a positive integer")
			return
		}
		user, err := h.repo.GetByID(r.Context(), id)
		if err != nil {
			writeUserRepoError(w, r, err)
			return
		}
		json.WriteResponse(w, http.StatusOK, json.Response{Data: []*models.User{user}})
		return
	}
	seek, err := utils.GetListOptions(r, readUsersPageMaxRecordLimit, repository.ListUsers)
	if err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	users, err := h.repo.Fetch(r.Context(), seek)
	if err != nil {
		writeUserRepoError(w, r, err)
		return
	}
	count, err := h.repo.Count(r.Context(), seek)
	if err != nil {
		writeUserRepoError(w, r, err)
		return
	}
	if users == nil {
		users = []*models.User{}
	}
	start, end := uint(0), uint(0)
	if len(users) > 0 {
		start, end = users[0].ID, users[len(users)-1].ID
	}
	w.Header().Set("Content-Range", fmt.Sprintf("users=%d-%d/%d", start, end, count))
	json.WriteResponse(w, http.StatusOK, json.Response{Data: users})
}

func (h *User) UpdateUser(w http.ResponseWriter, r *http.Request) {
	if h.requireAdmin(w, r) == nil {
		return
	}
	user, ok := readUserRequest(w, r)
	if !ok {
		return
	}
	if user.ID == 0 {
		json.WriteErrorResponse(w, http.StatusBadRequest, "id must be a positive integer")
		return
	}
	if err := models.ValidateVersion(user.Version); err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	fields := []string{"name", "password", "role"}
	if r.URL.Query().Has(fieldsParam) {
		fields = strings.Split(r.URL.Query().Get(fieldsParam), ",")
	}
	if err := user.ValidatePartialUserUpdate(fields); err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	if utils.IsStringInSlice("name", fields) {
		existing, err := h.repo.GetByUsername(r.Context(), user.Name)
		if writeContextError(w, r, err) {
			return
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			writeUserRepoError(w, r, err)
			return
		}
		if existing != nil && existing.ID != user.ID {
			writeUserRepoError(w, r, userrepo.ErrUsernameExists)
			return
		}
	}
	if utils.IsStringInSlice("password", fields) && user.Password != "" {
		if err := h.repo.HashPassword(user, user.Password); err != nil {
			writeUserRepoError(w, r, err)
			return
		}
	}
	if writeContextError(w, r, r.Context().Err()) {
		return
	}
	updated, err := h.repo.Update(r.Context(), user, fields)
	if err != nil {
		writeUserRepoError(w, r, err)
		return
	}
	json.WriteResponse(w, http.StatusOK, json.Response{Data: []*models.User{updated}})
}

func (h *User) DeleteUser(w http.ResponseWriter, r *http.Request) {
	claims := h.requireAdmin(w, r)
	if claims == nil {
		return
	}
	id, err := httputils.GetQueryParamAsUint(r, idParam)
	if err != nil || id == 0 {
		json.WriteErrorResponse(w, http.StatusBadRequest, "id must be a positive integer")
		return
	}
	if id == claims.UserID {
		json.WriteErrorResponse(w, http.StatusForbidden, "You cannot delete your own account")
		return
	}
	version, err := deleteVersion(r)
	if err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.repo.Delete(r.Context(), id, version); err != nil {
		writeUserRepoError(w, r, err)
		return
	}
	json.WriteResponse(w, http.StatusOK, json.Response{})
}

func (h *User) GetPasswordFormatMessage(w http.ResponseWriter, r *http.Request) {
	json.WriteResponse(w, http.StatusOK, json.Response{Data: models.PasswordFmtReqMsg()})
}
func (h *User) GetRolesList(w http.ResponseWriter, r *http.Request) {
	json.WriteResponse(w, http.StatusOK, json.Response{Data: roles.ValidRoles()})
}
func (h *User) GetPageMaxRecordLimit(w http.ResponseWriter, r *http.Request) {
	json.WriteResponse(w, http.StatusOK, json.Response{Data: readUsersPageMaxRecordLimit})
}

func (h *User) Login(w http.ResponseWriter, r *http.Request) {
	var input struct {
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	response := json.DecodeAndGetErrorResponse(w, r, &input, json.MAX_CREATE_REQUEST_SIZE_IN_BYTES)
	if response.Error != nil {
		json.WriteErrorResponse(w, response.Error.Code, response.Error.Message)
		return
	}
	user, err := h.repo.GetByUsername(r.Context(), strings.TrimSpace(input.Name))
	if writeContextError(w, r, err) {
		return
	}
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			json.WriteErrorResponse(w, http.StatusUnauthorized, "Invalid user credentials")
			return
		}
		writeUserRepoError(w, r, err)
		return
	}
	err = h.repo.CheckPassword(user, input.Password)
	if writeContextError(w, r, err) {
		return
	}
	if err != nil {
		json.WriteErrorResponse(w, http.StatusUnauthorized, "Invalid user credentials")
		return
	}
	config, err := jwtutils.LoadConfig()
	if err != nil {
		json.WriteErrorResponse(w, http.StatusInternalServerError, "Authentication is not configured")
		return
	}
	token, err := h.jwtRepo.GenerateToken(&config, user)
	if err != nil {
		json.WriteErrorResponse(w, http.StatusInternalServerError, "Authentication failed")
		return
	}
	json.WriteResponse(w, http.StatusOK, json.Response{Token: token})
}

// IsAuthorized checks the current session revision so credential/permission
// changes revoke old tokens permanently, even if a previous role is restored.
func (h *User) IsAuthorized(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next(w, r)
			return
		}
		claims, err := jwtutils.GetTokenClaims(r, h.jwtRepo)
		if err != nil {
			json.WriteErrorResponse(w, http.StatusUnauthorized, "Authentication required")
			return
		}
		user, err := h.repo.GetByID(r.Context(), claims.UserID)
		if writeContextError(w, r, err) {
			return
		}
		if err != nil {
			if errors.Is(err, gorm.ErrRecordNotFound) {
				json.WriteErrorResponse(w, http.StatusUnauthorized, "Account is no longer available")
				return
			}
			writeUserRepoError(w, r, err)
			return
		}
		if user.Role != claims.UserRole {
			json.WriteErrorResponse(w, http.StatusUnauthorized, "Account permissions changed; sign in again")
			return
		}
		if models.ValidateVersion(user.AuthVersion) != nil || user.AuthVersion != claims.AuthVersion {
			json.WriteErrorResponse(w, http.StatusUnauthorized, "Account credentials or permissions changed; sign in again")
			return
		}
		next(w, r)
	}
}

func (h *User) HasRole(next http.HandlerFunc, role string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if r.Method == http.MethodOptions {
			next(w, r)
			return
		}
		claims, err := jwtutils.GetTokenClaims(r, h.jwtRepo)
		if err != nil {
			json.WriteErrorResponse(w, http.StatusUnauthorized, "Authentication required")
			return
		}
		allowed, err := roles.HasRole(claims.UserRole, role)
		if err != nil || !allowed {
			json.WriteErrorResponse(w, http.StatusForbidden, "Insufficient permissions")
			return
		}
		next(w, r)
	}
}
