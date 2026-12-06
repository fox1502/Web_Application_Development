package model

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/google/uuid"
)


var SupportedResolutions = map[string]bool{
	"360p":  true,
	"480p":  true,
	"720p":  true,
	"1080p": true,
}

type VideoTask struct {
	ID         string    `json:"id"`
	Filename   string    `json:"filename"`
	Resolution string    `json:"resolution"`
	CreatedAt  time.Time `json:"created_at"`
}

func NewVideoTask(filename, resolution string) VideoTask {
	return VideoTask{
		ID:         uuid.NewString(),
		Filename:   filename,
		Resolution: resolution,
		CreatedAt:  time.Now().UTC(),
	}
}

func (t VideoTask) Validate() error {
	if t.ID == "" {
		return fmt.Errorf("empty task id")
	}
	if t.Filename == "" {
		return fmt.Errorf("empty filename")
	}
	if !SupportedResolutions[t.Resolution] {
		return fmt.Errorf("unsupported resolution %q", t.Resolution)
	}
	return nil
}

func Decode(body []byte) (VideoTask, error) {
	var t VideoTask
	if err := json.Unmarshal(body, &t); err != nil {
		return VideoTask{}, fmt.Errorf("unmarshaling failed: %w", err)
	}
	return t, t.Validate()
}
