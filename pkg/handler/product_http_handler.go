package handler

import (
	"errors"
	"fmt"
	"github.com/tragicpixel/fruitbar/pkg/driver"
	"github.com/tragicpixel/fruitbar/pkg/models"
	"github.com/tragicpixel/fruitbar/pkg/models/roles"
	"github.com/tragicpixel/fruitbar/pkg/repository"
	jwtrepo "github.com/tragicpixel/fruitbar/pkg/repository/jwt"
	productrepo "github.com/tragicpixel/fruitbar/pkg/repository/product"
	"github.com/tragicpixel/fruitbar/pkg/utils"
	httputils "github.com/tragicpixel/fruitbar/pkg/utils/http"
	"github.com/tragicpixel/fruitbar/pkg/utils/json"
	jwtutils "github.com/tragicpixel/fruitbar/pkg/utils/jwt"
	"gorm.io/gorm"
	"net/http"
	"strings"
)

type Product struct {
	repo    repository.Product
	jwtRepo repository.Jwt
}

func NewProductHandler(db *driver.DB) *Product {
	return &Product{repo: productrepo.NewPostgresProductRepo(db.Postgres), jwtRepo: jwtrepo.NewJWTRepository()}
}
func (h *Product) canWrite(w http.ResponseWriter, r *http.Request) bool {
	client, err := jwtutils.GetTokenClaims(r, h.jwtRepo)
	if err != nil {
		json.WriteErrorResponse(w, http.StatusUnauthorized, unauthorizedErrMsg)
		return false
	}
	if client.UserRole != roles.Admin {
		json.WriteErrorResponse(w, http.StatusForbidden, forbiddenUpdateProductErrMsg)
		return false
	}
	return true
}
func (h *Product) writeError(w http.ResponseWriter, r *http.Request, err error) {
	if writeContextError(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, repository.ErrConflict):
		json.WriteEditConflict(w)
	case errors.Is(err, gorm.ErrRecordNotFound):
		json.WriteErrorResponse(w, http.StatusNotFound, productNotFoundMsg)
	case errors.Is(err, productrepo.ErrInUse):
		json.WriteErrorResponse(w, http.StatusConflict, err.Error())
	default:
		json.WriteErrorResponse(w, http.StatusInternalServerError, internalServerErrMsg, err.Error())
	}
}
func (h *Product) CreateProduct(w http.ResponseWriter, r *http.Request) {
	if !h.canWrite(w, r) {
		return
	}
	var product models.Product
	response := json.DecodeAndGetErrorResponse(w, r, &product, json.MAX_CREATE_REQUEST_SIZE_IN_BYTES)
	if response.Error != nil {
		json.WriteErrorResponse(w, response.Error.Code, response.Error.Message)
		return
	}
	if product.ID != 0 {
		json.WriteErrorResponse(w, http.StatusBadRequest, "ID must not be set when creating a product")
		return
	}
	if err := product.IsValid(); err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := h.repo.Create(r.Context(), &product); err != nil {
		h.writeError(w, r, err)
		return
	}
	json.WriteResponse(w, http.StatusCreated, json.Response{Data: []*models.Product{&product}})
}
func (h *Product) GetProducts(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Has(idParam) {
		id, err := httputils.GetQueryParamAsUint(r, idParam)
		if err != nil || id == 0 {
			json.WriteErrorResponse(w, http.StatusBadRequest, "id must be greater than zero")
			return
		}
		product, err := h.repo.GetByID(r.Context(), id)
		if err != nil {
			h.writeError(w, r, err)
			return
		}
		json.WriteResponse(w, http.StatusOK, json.Response{Data: []*models.Product{product}})
		return
	}
	seek, err := utils.GetListOptions(r, readProductsPageMaxRecordLimit, repository.ListProducts)
	if err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	products, err := h.repo.Fetch(r.Context(), seek)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	count, err := h.repo.Count(r.Context(), seek)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	start, end := uint(0), uint(0)
	if len(products) > 0 {
		start = products[0].ID
		end = products[len(products)-1].ID
	}
	w.Header().Set("Content-Range", fmt.Sprintf("products=%d-%d/%d", start, end, count))
	json.WriteResponse(w, http.StatusOK, json.Response{Data: products})
}
func (h *Product) UpdateProduct(w http.ResponseWriter, r *http.Request) {
	if !h.canWrite(w, r) {
		return
	}
	var product models.Product
	response := json.DecodeAndGetErrorResponse(w, r, &product, json.MAX_CREATE_REQUEST_SIZE_IN_BYTES)
	if response.Error != nil {
		json.WriteErrorResponse(w, response.Error.Code, response.Error.Message)
		return
	}
	if product.ID == 0 {
		json.WriteErrorResponse(w, http.StatusBadRequest, "ID must be greater than zero")
		return
	}
	if err := models.ValidateVersion(product.Version); err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	var fields []string
	var err error
	if r.URL.Query().Has(fieldsParam) {
		fields = strings.Split(r.URL.Query().Get(fieldsParam), ",")
		err = product.PartialUpdateIsValid(fields)
	} else {
		err = product.IsValid()
	}
	if err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := h.repo.Update(r.Context(), &product, fields)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	json.WriteResponse(w, http.StatusOK, json.Response{Data: []*models.Product{updated}})
}
func (h *Product) DeleteProduct(w http.ResponseWriter, r *http.Request) {
	if !h.canWrite(w, r) {
		return
	}
	id, err := httputils.GetQueryParamAsUint(r, idParam)
	if err != nil || id == 0 {
		json.WriteErrorResponse(w, http.StatusBadRequest, "id must be greater than zero")
		return
	}
	version, err := deleteVersion(r)
	if err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.repo.Delete(r.Context(), id, version); err != nil {
		h.writeError(w, r, err)
		return
	}
	json.WriteResponse(w, http.StatusOK, json.Response{})
}
func (h *Product) GetPageMaxRecordLimit(w http.ResponseWriter, r *http.Request) {
	json.WriteResponse(w, http.StatusOK, json.Response{Data: readProductsPageMaxRecordLimit})
}
