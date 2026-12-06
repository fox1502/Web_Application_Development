package repository

import (
	"errors"
	"sort"
	"strings"
	"sync"

	"device-registry/internal/domain"
)

// ErrAlreadyExists повертається, якщо пристрій з таким ID вже є у сховищі
var ErrAlreadyExists = errors.New("device already exists")

// DeviceRepository — інтерфейс сховища пристроїв
type DeviceRepository interface {
	GetAll(filter domain.DeviceFilter) []domain.Device
	GetByID(id string) (domain.Device, bool)
	Create(device domain.Device) error
	Update(id string, device domain.Device) bool
	Delete(id string) bool
}

// MemoryDeviceRepository — сховище в пам'яті, захищене RWMutex
type MemoryDeviceRepository struct {
	mu      sync.RWMutex
	storage map[string]domain.Device
}

func NewMemoryDeviceRepository() *MemoryDeviceRepository {
	return &MemoryDeviceRepository{
		storage: make(map[string]domain.Device),
	}
}

// GetAll повертає пристрої, які підходять під усі задані критерії.
// Читання, тому RLock — інші горутини теж можуть читати одночасно.
func (r *MemoryDeviceRepository) GetAll(filter domain.DeviceFilter) []domain.Device {
	r.mu.RLock()
	defer r.mu.RUnlock()

	result := make([]domain.Device, 0, len(r.storage))
	for _, d := range r.storage {
		if filter.Status != "" && !strings.EqualFold(d.Status, filter.Status) {
			continue
		}
		if filter.Type != "" && !strings.EqualFold(d.Type, filter.Type) {
			continue
		}
		result = append(result, d)
	}

	// map не гарантує порядок, тому сортуємо за ID, щоб відповідь була стабільною
	sort.Slice(result, func(i, j int) bool { return result[i].ID < result[j].ID })
	return result
}

func (r *MemoryDeviceRepository) GetByID(id string) (domain.Device, bool) {
	r.mu.RLock()
	defer r.mu.RUnlock()

	device, exists := r.storage[id]
	return device, exists
}

func (r *MemoryDeviceRepository) Create(device domain.Device) error {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.storage[device.ID]; exists {
		return ErrAlreadyExists
	}
	r.storage[device.ID] = device
	return nil
}

// Update замінює пристрій. ID беремо з URL, а не з тіла запиту.
func (r *MemoryDeviceRepository) Update(id string, device domain.Device) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.storage[id]; !exists {
		return false
	}
	device.ID = id
	r.storage[id] = device
	return true
}

func (r *MemoryDeviceRepository) Delete(id string) bool {
	r.mu.Lock()
	defer r.mu.Unlock()

	if _, exists := r.storage[id]; !exists {
		return false
	}
	delete(r.storage, id)
	return true
}
