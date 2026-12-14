package validation

import (
	"fmt"
	"net/mail"
	"strconv"
	"strings"

	"velora-go/framework/database"
)

// ValidationError carries Laravel-style 422 field errors.
type ValidationError struct {
	Message string              `json:"message"`
	Errors  map[string][]string `json:"errors"`
}

func (e *ValidationError) Error() string {
	return e.Message
}

// Validator validates maps against Laravel pipe-delimited rule strings.
type Validator struct {
	dm *database.DatabaseManager
}

// NewValidator creates a Validator optionally backed by DatabaseManager for unique/exists rules.
func NewValidator(dm *database.DatabaseManager) *Validator {
	return &Validator{dm: dm}
}

// Validate checks data against rules and returns validated subset or *ValidationError.
func (v *Validator) Validate(data map[string]any, rules map[string]string) (map[string]any, error) {
	errs := map[string][]string{}
	validated := map[string]any{}

	for field, ruleStr := range rules {
		ruleList := strings.Split(ruleStr, "|")
		val, exists := data[field]

		hasSometimes := false
		for _, r := range ruleList {
			if r == "sometimes" {
				hasSometimes = true
				break
			}
		}
		if hasSometimes && !exists {
			continue
		}

		fieldValid := true
		for _, rawRule := range ruleList {
			rawRule = strings.TrimSpace(rawRule)
			if rawRule == "" || rawRule == "sometimes" {
				continue
			}
			name, param, _ := strings.Cut(rawRule, ":")
			if msg := v.checkRule(field, val, exists, name, param, data); msg != "" {
				errs[field] = append(errs[field], msg)
				fieldValid = false
			}
		}
		if fieldValid && exists {
			validated[field] = val
		}
	}

	if len(errs) > 0 {
		return nil, &ValidationError{
			Message: "The given data was invalid.",
			Errors:  errs,
		}
	}
	return validated, nil
}

func (v *Validator) checkRule(field string, val any, exists bool, name, param string, data map[string]any) string {
	isEmpty := !exists || val == nil || strings.TrimSpace(fmt.Sprint(val)) == ""
	if name == "required" {
		if isEmpty {
			return fmt.Sprintf("The %s field is required.", field)
		}
		return ""
	}
	if isEmpty {
		return ""
	}

	switch name {
	case "string":
		if _, ok := val.(string); !ok {
			return fmt.Sprintf("The %s must be a string.", field)
		}
	case "boolean":
		if _, ok := val.(bool); !ok {
			return fmt.Sprintf("The %s field must be true or false.", field)
		}
	case "numeric":
		switch val.(type) {
		case int, int64, float64, float32:
		default:
			if _, err := strconv.ParseFloat(fmt.Sprint(val), 64); err != nil {
				return fmt.Sprintf("The %s must be a number.", field)
			}
		}
	case "email":
		if _, err := mail.ParseAddress(fmt.Sprint(val)); err != nil {
			return fmt.Sprintf("The %s must be a valid email address.", field)
		}
	case "min":
		limit, _ := strconv.Atoi(param)
		if s, ok := val.(string); ok && len(s) < limit {
			return fmt.Sprintf("The %s must be at least %d characters.", field, limit)
		}
	case "max":
		limit, _ := strconv.Atoi(param)
		if s, ok := val.(string); ok && len(s) > limit {
			return fmt.Sprintf("The %s may not be greater than %d characters.", field, limit)
		}
	case "in":
		allowed := strings.Split(param, ",")
		sv := fmt.Sprint(val)
		found := false
		for _, a := range allowed {
			if sv == strings.TrimSpace(a) {
				found = true
				break
			}
		}
		if !found {
			return fmt.Sprintf("The selected %s is invalid.", field)
		}
	case "confirmed":
		confirmVal, ok := data[field+"_confirmation"]
		if !ok || fmt.Sprint(confirmVal) != fmt.Sprint(val) {
			return fmt.Sprintf("The %s confirmation does not match.", field)
		}
	case "unique":
		if v.dm != nil {
			parts := strings.Split(param, ",")
			table := parts[0]
			col := field
			if len(parts) > 1 && parts[1] != "" {
				col = parts[1]
			}
			row, err := v.dm.Table(table).Where(col, val).First()
			if err == nil && row != nil {
				return fmt.Sprintf("The %s has already been taken.", field)
			}
		}
	case "exists":
		if v.dm != nil {
			parts := strings.Split(param, ",")
			table := parts[0]
			col := field
			if len(parts) > 1 && parts[1] != "" {
				col = parts[1]
			}
			row, err := v.dm.Table(table).Where(col, val).First()
			if err != nil || row == nil {
				return fmt.Sprintf("The selected %s is invalid.", field)
			}
		}
	}
	return ""
}
