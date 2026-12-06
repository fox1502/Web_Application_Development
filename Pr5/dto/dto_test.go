package dto

import (
	"testing"

	"github.com/gin-gonic/gin/binding"
)

func TestCreateIncidentPriority(t *testing.T) {
	good := CreateIncidentDTO{Title: "Overheating", Description: "85C", Priority: "critical"}
	if err := binding.Validator.ValidateStruct(&good); err != nil {
		t.Errorf("валідний інцидент не пройшов: %v", err)
	}

	bad := CreateIncidentDTO{Title: "Overheating", Description: "85C", Priority: "urgent"}
	if err := binding.Validator.ValidateStruct(&bad); err == nil {
		t.Error("пріоритет urgent має бути відхилений")
	}
}

func TestCreateIncidentTitleLength(t *testing.T) {
	short := CreateIncidentDTO{Title: "ab", Description: "85C", Priority: "low"}
	if err := binding.Validator.ValidateStruct(&short); err == nil {
		t.Error("заголовок з двох символів має бути відхилений")
	}
}

func TestRegisterValidation(t *testing.T) {
	badEmail := RegisterDTO{Email: "not-an-email", Password: "secret1"}
	if err := binding.Validator.ValidateStruct(&badEmail); err == nil {
		t.Error("некоректний email має бути відхилений")
	}

	shortPassword := RegisterDTO{Email: "a@b.com", Password: "123"}
	if err := binding.Validator.ValidateStruct(&shortPassword); err == nil {
		t.Error("пароль коротший за 6 символів має бути відхилений")
	}
}
