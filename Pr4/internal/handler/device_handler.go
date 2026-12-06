package handler

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/go-chi/chi/v5"

	"device-registry/internal/domain"
	"device-registry/internal/repository"
)

type DeviceHandler struct {
	repo    repository.DeviceRepository
	counter atomic.Int64
}

func NewDeviceHandler(repo repository.DeviceRepository) *DeviceHandler {
	return &DeviceHandler{repo: repo}
}

func (h *DeviceHandler) Routes(r chi.Router) {
	r.Get("/", h.List)
	r.Post("/", h.Create)

	r.Route("/{id}", func(r chi.Router) {
		r.Get("/", h.Get)
		r.Put("/", h.Update)
		r.Delete("/", h.Delete)
	})
}

func (h *DeviceHandler) List(w http.ResponseWriter, r *http.Request) {
	filter := domain.DeviceFilter{
		Status: strings.TrimSpace(r.URL.Query().Get("status")),
		Type:   strings.TrimSpace(r.URL.Query().Get("type")),
	}
	WriteJSON(w, http.StatusOK, h.repo.GetAll(filter))
}

func (h *DeviceHandler) Get(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	device, ok := h.repo.GetByID(id)
	if !ok {
		notFound(w, id)
		return
	}
	WriteJSON(w, http.StatusOK, device)
}

func (h *DeviceHandler) Create(w http.ResponseWriter, r *http.Request) {
	device, ok := decodeDevice(w, r)
	if !ok {
		return
	}

	device.ID = fmt.Sprintf("dev-%03d", h.counter.Add(1))
	device.UpdatedAt = time.Now().UTC()

	if err := h.repo.Create(device); err != nil {
		if errors.Is(err, repository.ErrAlreadyExists) {
			WriteError(w, http.StatusConflict, "Conflict",
				fmt.Sprintf("Device with ID '%s' already exists", device.ID))
			return
		}
		WriteError(w, http.StatusInternalServerError, "Internal Server Error", "Could not save device")
		return
	}

	w.Header().Set("Location", "/api/v1/devices/"+device.ID)
	WriteJSON(w, http.StatusCreated, device)
}

func (h *DeviceHandler) Update(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	// спочатку перевіряємо, що пристрій існує, щоб для неіснуючого ID віддати 404
	if _, exists := h.repo.GetByID(id); !exists {
		notFound(w, id)
		return
	}

	device, ok := decodeDevice(w, r)
	if !ok {
		return
	}
	device.ID = id
	device.UpdatedAt = time.Now().UTC()

	if !h.repo.Update(id, device) {
		notFound(w, id)
		return
	}
	WriteJSON(w, http.StatusOK, device)
}

func (h *DeviceHandler) Delete(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")

	if !h.repo.Delete(id) {
		notFound(w, id)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (h *DeviceHandler) Panic(w http.ResponseWriter, r *http.Request) {
	panic("тестова паніка в обробнику")
}

func notFound(w http.ResponseWriter, id string) {
	WriteError(w, http.StatusNotFound, "Resource Not Found",
		fmt.Sprintf("Device with ID '%s' does not exist in registry", id))
}

func decodeDevice(w http.ResponseWriter, r *http.Request) (domain.Device, bool) {
	var device domain.Device

	r.Body = http.MaxBytesReader(w, r.Body, 1<<20) // не більше 1 МБ
	if err := json.NewDecoder(r.Body).Decode(&device); err != nil {
		msg := "Request body is not a valid JSON"
		if errors.Is(err, io.EOF) {
			msg = "Request body is empty"
		}
		WriteError(w, http.StatusBadRequest, "Bad Request", msg)
		return device, false
	}

	device.Name = strings.TrimSpace(device.Name)
	device.IPAddress = strings.TrimSpace(device.IPAddress)
	device.Type = strings.TrimSpace(device.Type)
	device.Status = strings.ToLower(strings.TrimSpace(device.Status))

	var missing []string
	if device.Name == "" {
		missing = append(missing, "name")
	}
	if device.IPAddress == "" {
		missing = append(missing, "ip_address")
	}
	if device.Type == "" {
		missing = append(missing, "type")
	}
	if len(missing) > 0 {
		WriteError(w, http.StatusBadRequest, "Validation Error",
			"Required fields are missing: "+strings.Join(missing, ", "))
		return device, false
	}

	if net.ParseIP(device.IPAddress) == nil {
		WriteError(w, http.StatusBadRequest, "Validation Error",
			fmt.Sprintf("Field 'ip_address' contains invalid IP: '%s'", device.IPAddress))
		return device, false
	}

	if device.Status == "" {
		device.Status = domain.StatusOffline
	}
	if device.Status != domain.StatusOnline && device.Status != domain.StatusOffline {
		WriteError(w, http.StatusBadRequest, "Validation Error",
			"Field 'status' must be 'online' or 'offline'")
		return device, false
	}

	return device, true
}
