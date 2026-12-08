package handler

import (
	"fmt"
	"net/http"

	"github.com/tragicpixel/fruitbar/pkg/models/roles"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	"github.com/tragicpixel/fruitbar/pkg/utils"
	httputils "github.com/tragicpixel/fruitbar/pkg/utils/http"
	"github.com/tragicpixel/fruitbar/pkg/utils/json"
	jwtutils "github.com/tragicpixel/fruitbar/pkg/utils/jwt"
	"gorm.io/gorm"
)

const accountLookupLimit = 50

// GetAccounts exposes only labels needed for order ownership. User administration
// remains admin-only; customer scope is applied before database counts and pages.
func (h *User) GetAccounts(w http.ResponseWriter, r *http.Request) {
	claims, err := jwtutils.GetTokenClaims(r, h.jwtRepo)
	if err != nil {
		json.WriteErrorResponse(w, http.StatusUnauthorized, "Authentication required")
		return
	}
	if err := roles.IsValid(claims.UserRole); err != nil {
		json.WriteErrorResponse(w, http.StatusForbidden, "Account lookup is not permitted")
		return
	}
	query := r.URL.Query()
	for key, values := range query {
		if key != "id" && key != "q" && key != "limit" && key != "offset" {
			json.WriteErrorResponse(w, http.StatusBadRequest, fmt.Sprintf("query parameter %s is not supported for account lookup", key))
			return
		}
		if len(values) != 1 {
			json.WriteErrorResponse(w, http.StatusBadRequest, fmt.Sprintf("query parameter %s must appear once", key))
			return
		}
	}
	var accountID *uint
	if claims.UserRole == roles.Customer {
		accountID = &claims.UserID
	}
	var seek *repository.PageSeekOptions
	if query.Has("id") {
		if len(query) != 1 {
			json.WriteErrorResponse(w, http.StatusBadRequest, "id cannot be combined with account list parameters")
			return
		}
		id, err := httputils.GetQueryParamAsUint(r, "id")
		if err != nil || id == 0 || uint64(id) > 1<<63-1 {
			json.WriteErrorResponse(w, http.StatusBadRequest, "id must be a positive database integer")
			return
		}
		if accountID != nil && id != *accountID {
			json.WriteErrorResponse(w, http.StatusForbidden, "Customers can look up only their own account")
			return
		}
		accountID = &id
		seek = &repository.PageSeekOptions{RecordLimit: 1, Sort: "name", Order: "asc"}
	} else {
		seek, err = utils.GetListOptions(r, accountLookupLimit, repository.ListUsers)
		if err != nil {
			json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
			return
		}
		seek.Sort = "name"
	}
	accounts, count, err := h.repo.LookupAccounts(r.Context(), seek, accountID)
	if err != nil {
		writeUserRepoError(w, r, err)
		return
	}
	if query.Has("id") {
		if len(accounts) == 0 {
			writeUserRepoError(w, r, gorm.ErrRecordNotFound)
			return
		}
	} else {
		start, end := uint(0), uint(0)
		if len(accounts) > 0 {
			start, end = accounts[0].ID, accounts[len(accounts)-1].ID
		}
		w.Header().Set("Content-Range", fmt.Sprintf("accounts=%d-%d/%d", start, end, count))
	}
	json.WriteResponse(w, http.StatusOK, json.Response{Data: accounts})
}
