package handler

// Handler pengelolaan peran & hak akses (RBAC dinamis) — semua route
// di grup ini dijaga izin roles.manage (bawaan: Owner).

import (
	"errors"
	"net/http"

	"github.com/gin-gonic/gin"

	"inventrack/backend/internal/middleware"
	"inventrack/backend/internal/service"
	"inventrack/backend/internal/util"
)

func gagalRole(c *gin.Context, err error) {
	var tk service.ErrTidakKetemu
	if errors.As(err, &tk) {
		util.Fail(c.Writer, http.StatusNotFound, tk.Error())
		return
	}
	var ev service.ErrValidasi
	if errors.As(err, &ev) {
		util.Fail(c.Writer, http.StatusUnprocessableEntity, ev.Error())
		return
	}
	util.Fail(c.Writer, http.StatusInternalServerError, "kesalahan server")
}

// ListRoles: GET /api/v1/roles → katalog izin + daftar peran & matriksnya.
func (h *Handler) ListRoles(c *gin.Context) {
	roles, err := h.RolesSvc.Daftar(middleware.User(c))
	if err != nil {
		util.Fail(c.Writer, http.StatusInternalServerError, "gagal membaca peran")
		return
	}
	util.OK(c.Writer, http.StatusOK, gin.H{"katalog": h.RolesSvc.Katalog(), "peran": roles})
}

// CreateRole: POST /api/v1/roles
func (h *Handler) CreateRole(c *gin.Context) {
	var in service.CreateRoleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	role, err := h.RolesSvc.BuatPeran(middleware.User(c), in)
	if err != nil {
		gagalRole(c, err)
		return
	}
	util.OK(c.Writer, http.StatusCreated, role)
}

// UpdateRole: PUT /api/v1/roles/:nama (label & cakupan)
func (h *Handler) UpdateRole(c *gin.Context) {
	var in service.UpdateRoleInput
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	role, err := h.RolesSvc.UbahPeran(middleware.User(c), c.Param("nama"), in)
	if err != nil {
		gagalRole(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, role)
}

// UpdateRolePermissions: PUT /api/v1/roles/:nama/permissions {izin:[...]}
func (h *Handler) UpdateRolePermissions(c *gin.Context) {
	var in struct {
		Perms []string `json:"izin"`
	}
	if err := c.ShouldBindJSON(&in); err != nil {
		util.Fail(c.Writer, http.StatusBadRequest, "body JSON tidak valid")
		return
	}
	role, err := h.RolesSvc.GantiIzin(middleware.User(c), c.Param("nama"), in.Perms)
	if err != nil {
		gagalRole(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, role)
}

// DeleteRole: DELETE /api/v1/roles/:nama
func (h *Handler) DeleteRole(c *gin.Context) {
	if err := h.RolesSvc.HapusPeran(middleware.User(c), c.Param("nama")); err != nil {
		gagalRole(c, err)
		return
	}
	util.OK(c.Writer, http.StatusOK, gin.H{"terhapus": c.Param("nama")})
}
