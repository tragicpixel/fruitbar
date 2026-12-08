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
	orderrepo "github.com/tragicpixel/fruitbar/pkg/repository/order"
	"github.com/tragicpixel/fruitbar/pkg/utils"
	httputils "github.com/tragicpixel/fruitbar/pkg/utils/http"
	"github.com/tragicpixel/fruitbar/pkg/utils/json"
	jwtutils "github.com/tragicpixel/fruitbar/pkg/utils/jwt"
	"gorm.io/gorm"
)

// Order handles order CRUD. Prices and tax are always calculated by the server.
type Order struct {
	repo    repository.Order
	jwtRepo repository.Jwt
	taxRate float64
}

func NewOrderHandler(db *driver.DB, taxRate float64) *Order {
	return &Order{repo: orderrepo.NewPostgresOrderRepo(db.Postgres), jwtRepo: jwtrepo.NewJWTRepository(), taxRate: taxRate}
}

type orderItemInput struct {
	ProductID uint `json:"productid"`
	Quantity  int  `json:"quantity"`
}
type orderInput struct {
	ID          uint                `json:"ID"`
	Version     int64               `json:"version"`
	OwnerID     *uint               `json:"ownerid"`
	Items       *[]*orderItemInput  `json:"items"`
	PaymentInfo *models.PaymentInfo `json:"paymentinfo"`
}

func (input *orderInput) apply(o *models.Order, fields []string) error {
	for _, field := range fields {
		switch field {
		case "ownerid":
			if input.OwnerID == nil {
				return errors.New("ownerid is required")
			}
			o.OwnerID = *input.OwnerID
		case "paymentinfo":
			if input.PaymentInfo == nil {
				return errors.New("paymentinfo is required")
			}
			o.PaymentInfo = *input.PaymentInfo
		case "items":
			if input.Items == nil {
				return errors.New("items are required")
			}
			o.Items = make([]*models.Item, 0, len(*input.Items))
			for _, item := range *input.Items {
				if item == nil {
					return errors.New("items must not contain null")
				}
				o.Items = append(o.Items, &models.Item{ProductID: item.ProductID, Quantity: item.Quantity})
			}
		default:
			return fmt.Errorf("field %s is not editable", field)
		}
	}
	return nil
}
func (h *Order) client(w http.ResponseWriter, r *http.Request) *models.JwtClaim {
	client, err := jwtutils.GetTokenClaims(r, h.jwtRepo)
	if err != nil {
		json.WriteErrorResponse(w, http.StatusUnauthorized, unauthorizedErrMsg)
		return nil
	}
	if err := roles.IsValid(client.UserRole); err != nil {
		json.WriteErrorResponse(w, http.StatusForbidden, unauthorizedErrMsg)
		return nil
	}
	return client
}
func (h *Order) writeError(w http.ResponseWriter, r *http.Request, err error) {
	if writeContextError(w, r, err) {
		return
	}
	switch {
	case errors.Is(err, repository.ErrIdempotencyConflict):
		json.WriteResponse(w, http.StatusConflict, json.Response{Error: &json.ErrorResponse{
			Code: http.StatusConflict, Kind: "idempotency_conflict",
			Message: "This submission was already used for a different order. Retry the original order before starting another one.",
		}})
	case errors.Is(err, repository.ErrIdempotencyUnavailable):
		json.WriteResponse(w, http.StatusConflict, json.Response{Error: &json.ErrorResponse{
			Code: http.StatusConflict, Kind: "idempotency_unavailable",
			Message: "The order from this submission is no longer available. Check the orders list before starting a new order.",
		}})
	case errors.Is(err, repository.ErrConflict):
		json.WriteEditConflict(w)
	case errors.Is(err, gorm.ErrRecordNotFound):
		json.WriteErrorResponse(w, http.StatusNotFound, orderNotFoundMsg)
	case errors.Is(err, orderrepo.ErrForbidden):
		json.WriteErrorResponse(w, http.StatusForbidden, forbiddenUpdateOrderErrMsg)
	case errors.Is(err, orderrepo.ErrInvalidOrder):
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
	default:
		json.WriteErrorResponse(w, http.StatusInternalServerError, internalServerErrMsg, err.Error())
	}
}

func (h *Order) CreateOrder(w http.ResponseWriter, r *http.Request) {
	client := h.client(w, r)
	if client == nil {
		return
	}
	keys := r.Header.Values("Idempotency-Key")
	if len(keys) > 1 || (len(keys) == 1 && !repository.ValidIdempotencyKey(keys[0])) {
		json.WriteErrorResponse(w, http.StatusBadRequest, "Idempotency-Key must be one value containing 1 to 128 letters, numbers, dots, underscores, colons, or hyphens.")
		return
	}
	var input orderInput
	response := json.DecodeAndGetErrorResponse(w, r, &input, json.MAX_CREATE_REQUEST_SIZE_IN_BYTES)
	if response.Error != nil {
		json.WriteErrorResponse(w, response.Error.Code, response.Error.Message)
		return
	}
	if input.ID != 0 {
		json.WriteErrorResponse(w, http.StatusBadRequest, "ID must not be set when creating an order")
		return
	}
	if input.OwnerID == nil {
		input.OwnerID = &client.UserID
	}
	order := models.Order{TaxRate: h.taxRate}
	if err := input.apply(&order, []string{"ownerid", "items", "paymentinfo"}); err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	if client.UserRole == roles.Customer && order.OwnerID != client.UserID {
		json.WriteErrorResponse(w, http.StatusForbidden, forbiddenCreateOrderErrMsg)
		return
	}
	if len(keys) == 1 {
		saved, err := h.repo.CreateIdempotent(r.Context(), &order, client.UserID, keys[0], client.UserRole == roles.Customer)
		if err != nil {
			h.writeError(w, r, err)
			return
		}
		json.WriteResponse(w, http.StatusCreated, json.Response{Data: []*models.Order{saved}})
		return
	}
	if _, _, err := h.repo.Create(r.Context(), &order); err != nil {
		h.writeError(w, r, err)
		return
	}
	json.WriteResponse(w, http.StatusCreated, json.Response{Data: []*models.Order{&order}})
}
func (h *Order) GetOrders(w http.ResponseWriter, r *http.Request) {
	client := h.client(w, r)
	if client == nil {
		return
	}
	if r.URL.Query().Has(idParam) {
		id, err := httputils.GetQueryParamAsUint(r, idParam)
		if err != nil || id == 0 {
			json.WriteErrorResponse(w, http.StatusBadRequest, "id must be greater than zero")
			return
		}
		order, err := h.repo.GetByID(r.Context(), id)
		if err != nil {
			h.writeError(w, r, err)
			return
		}
		if client.UserRole == roles.Customer && order.OwnerID != client.UserID {
			json.WriteErrorResponse(w, http.StatusForbidden, forbiddenReadOrderErrMsg)
			return
		}
		json.WriteResponse(w, http.StatusOK, json.Response{Data: []*models.Order{order}})
		return
	}
	seek, err := utils.GetListOptions(r, readOrdersPageMaxRecordLimit, repository.ListOrders)
	if err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	if client.UserRole == roles.Customer {
		if seek.OwnerID != nil && *seek.OwnerID != client.UserID {
			json.WriteErrorResponse(w, http.StatusForbidden, forbiddenReadOrderErrMsg)
			return
		}
		seek.OwnerID = &client.UserID
	}
	orders, err := h.repo.Fetch(r.Context(), seek)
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
	if len(orders) > 0 {
		start = orders[0].ID
		end = orders[len(orders)-1].ID
	}
	w.Header().Set("Content-Range", fmt.Sprintf("orders=%d-%d/%d", start, end, count))
	json.WriteResponse(w, http.StatusOK, json.Response{Data: orders})
}
func (h *Order) UpdateOrder(w http.ResponseWriter, r *http.Request) {
	client := h.client(w, r)
	if client == nil {
		return
	}
	var input orderInput
	response := json.DecodeAndGetErrorResponse(w, r, &input, json.MAX_CREATE_REQUEST_SIZE_IN_BYTES)
	if response.Error != nil {
		json.WriteErrorResponse(w, response.Error.Code, response.Error.Message)
		return
	}
	if input.ID == 0 {
		json.WriteErrorResponse(w, http.StatusBadRequest, "ID must be greater than zero")
		return
	}
	if err := models.ValidateVersion(input.Version); err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	stored, err := h.repo.GetByID(r.Context(), input.ID)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	if client.UserRole == roles.Customer && stored.OwnerID != client.UserID {
		json.WriteErrorResponse(w, http.StatusForbidden, forbiddenUpdateOrderErrMsg)
		return
	}
	fields := []string{"ownerid", "items", "paymentinfo"}
	if r.URL.Query().Has(fieldsParam) {
		fields = strings.Split(r.URL.Query().Get(fieldsParam), ",")
	}
	order := models.Order{TaxRate: h.taxRate}
	order.ID = input.ID
	order.Version = input.Version
	if err := input.apply(&order, fields); err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	ownerScope := []uint{}
	if client.UserRole == roles.Customer {
		ownerScope = append(ownerScope, client.UserID)
	}
	updated, err := h.repo.Update(r.Context(), &order, fields, ownerScope...)
	if err != nil {
		h.writeError(w, r, err)
		return
	}
	json.WriteResponse(w, http.StatusOK, json.Response{Data: []*models.Order{updated}})
}
func (h *Order) DeleteOrder(w http.ResponseWriter, r *http.Request) {
	client := h.client(w, r)
	if client == nil {
		return
	}
	id, err := httputils.GetQueryParamAsUint(r, idParam)
	if err != nil || id == 0 {
		json.WriteErrorResponse(w, http.StatusBadRequest, "id must be greater than zero")
		return
	}
	ownerScope := []uint{}
	if client.UserRole == roles.Customer {
		ownerScope = append(ownerScope, client.UserID)
	}
	version, err := deleteVersion(r)
	if err != nil {
		json.WriteErrorResponse(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.repo.Delete(r.Context(), id, version, ownerScope...); err != nil {
		h.writeError(w, r, err)
		return
	}
	json.WriteResponse(w, http.StatusOK, json.Response{})
}
func (h *Order) GetPageMaxRecordLimit(w http.ResponseWriter, r *http.Request) {
	json.WriteResponse(w, http.StatusOK, json.Response{Data: readOrdersPageMaxRecordLimit})
}
