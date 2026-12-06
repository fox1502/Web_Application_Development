package handler

import (
	"log"
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"incident-tracker/dto"
	"incident-tracker/models"
)

func (h *Handler) ListIncidentsHandler(c *gin.Context) {
	incidents := []models.Incident{}
	if err := h.DB.Order("id").Find(&incidents).Error; err != nil {
		log.Println("помилка читання інцидентів:", err)
		sendError(c, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	c.JSON(http.StatusOK, incidents)
}

func (h *Handler) GetIncidentHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		sendError(c, http.StatusBadRequest, "Incident id must be a positive integer")
		return
	}

	var incident models.Incident
	if err := h.DB.First(&incident, id).Error; err != nil {
		sendError(c, http.StatusNotFound, "Incident not found")
		return
	}
	c.JSON(http.StatusOK, incident)
}

func (h *Handler) CreateIncidentHandler(c *gin.Context) {
	var input dto.CreateIncidentDTO
	if err := c.ShouldBindJSON(&input); err != nil {
		sendBindError(c, err)
		return
	}
	// userID поклав у контекст AuthMiddleware
	userID, _ := c.Get("userID")
	uid, _ := userID.(uint)

	incident := models.Incident{
		Title:       strings.TrimSpace(input.Title),
		Description: strings.TrimSpace(input.Description),
		Priority:    input.Priority,
		Status:      "open",
		UserID:      uid,
	}
	if err := h.DB.Create(&incident).Error; err != nil {
		log.Println("помилка створення інциденту:", err)
		sendError(c, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	c.JSON(http.StatusCreated, incident)
}

func (h *Handler) UpdateStatusHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		sendError(c, http.StatusBadRequest, "Incident id must be a positive integer")
		return
	}

	var input dto.UpdateStatusDTO
	if err := c.ShouldBindJSON(&input); err != nil {
		sendBindError(c, err)
		return
	}

	var incident models.Incident
	if err := h.DB.First(&incident, id).Error; err != nil {
		sendError(c, http.StatusNotFound, "Incident not found")
		return
	}

	incident.Status = input.Status
	if err := h.DB.Save(&incident).Error; err != nil {
		log.Println("помилка оновлення статусу:", err)
		sendError(c, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	c.JSON(http.StatusOK, incident)
}

func (h *Handler) DeleteIncidentHandler(c *gin.Context) {
	id, err := strconv.Atoi(c.Param("id"))
	if err != nil || id <= 0 {
		sendError(c, http.StatusBadRequest, "Incident id must be a positive integer")
		return
	}

	result := h.DB.Delete(&models.Incident{}, id)
	if result.Error != nil {
		log.Println("помилка видалення інциденту:", result.Error)
		sendError(c, http.StatusInternalServerError, "Internal Server Error")
		return
	}
	if result.RowsAffected == 0 {
		sendError(c, http.StatusNotFound, "Incident not found")
		return
	}
	c.Status(http.StatusNoContent)
}
