package handler

import (
	"net/http"

	"singgah-pos-backend/internal/usecase"

	"github.com/gin-gonic/gin"
)

type PermissionHandler struct {
	uc *usecase.PermissionUsecase
}

func NewPermissionHandler(uc *usecase.PermissionUsecase) *PermissionHandler {
	return &PermissionHandler{uc: uc}
}

func (h *PermissionHandler) GetMine(c *gin.Context) {
	role, _ := c.Get("user_role")
	roleStr, _ := role.(string)
	c.JSON(http.StatusOK, gin.H{
		"role":    roleStr,
		"modules": h.uc.EffectiveMap(roleStr),
	})
}

func (h *PermissionHandler) GetMatrix(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"modules": h.uc.ModuleMatrix()})
}

func (h *PermissionHandler) Save(c *gin.Context) {
	var req struct {
		Changes []usecase.PermissionChange `json:"changes"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid input"})
		return
	}
	actorID, _ := c.Get("user_id")
	uid, _ := actorID.(uint)
	actorName, _ := c.Get("user_name")
	name, _ := actorName.(string)
	if err := h.uc.SaveChangesWithActor(req.Changes, uid, name); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"message": "saved"})
}
