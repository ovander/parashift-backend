package handler

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/google/uuid"
	"github.com/ovander/parashift/internal/apispec"
	"github.com/ovander/parashift/internal/dto"
	"github.com/ovander/parashift/internal/model"
	"github.com/ovander/parashift/internal/service"
	"github.com/stretchr/testify/require"
)

// specSchemas maps each schema of openapi.yaml that mirrors a Go type to that
// type. A new request or response type goes here and in the spec.
var specSchemas = map[string]any{
	"AIInsight":                          dto.AIInsightResponse{},
	"AddEmployeeQualificationRequest":    dto.AddEmployeeQualificationRequest{},
	"AdminDashboard":                     service.AdminDashboard{},
	"AdminStats":                         service.AdminStats{},
	"Assignment":                         dto.AssignmentResponse{},
	"AuditLog":                           auditLogResponse{},
	"Availability":                       dto.AvailabilityResponse{},
	"CoverageReport":                     dto.CoverageReport{},
	"CoverageRequirement":                dto.CoverageRequirementResponse{},
	"CoverageRequirementRequest":         dto.CoverageRequirementRequest{},
	"CoverageSlot":                       dto.CoverageSlot{},
	"CreateAssignmentRequest":            dto.CreateAssignmentRequest{},
	"CreateEmployeeRequest":              dto.CreateEmployeeRequest{},
	"CreateQualificationRequest":         dto.CreateQualificationRequest{},
	"CreateRuleRequest":                  dto.CreateRuleRequest{},
	"CreateShiftRequest":                 dto.CreateShiftInstanceRequest{},
	"CreateShiftSlotRequest":             dto.CreateShiftSlotRequest{},
	"CreateStoreExceptionRequest":        createStoreExceptionRequest{},
	"CreateStoreRequest":                 dto.CreateStoreRequest{},
	"CreateSwapRequest":                  dto.CreateSwapRequest{},
	"Employee":                           dto.EmployeeResponse{},
	"EmployeeQualification":              dto.EmployeeQualificationResponse{},
	"EmployeeQualificationList":          dto.EmployeeQualificationListResponse{},
	"LeaveImpact":                        dto.LeaveImpactResponse{},
	"LeaveRequest":                       dto.LeaveRequestResponse{},
	"Me":                                 MeResponse{},
	"Metadata":                           metadataResponse{},
	"MyShift":                            service.ShiftWithAssignment{},
	"OptimizeSchedule":                   dto.OptimizeScheduleResponse{},
	"Options":                            optionsResponse{},
	"PlanSnapshot":                       dto.PlanSnapshotResponse{},
	"PlanningModelMetrics":               dto.PlanningModelMetricsResponse{},
	"PublicHoliday":                      holidayResponse{},
	"PublishPlanRequest":                 dto.PublishPlanRequest{},
	"Qualification":                      dto.QualificationResponse{},
	"QualificationList":                  dto.QualificationListResponse{},
	"RecordOverrideRequest":              dto.RecordOverrideRequest{},
	"ResendInviteResult":                 service.ResendInviteResult{},
	"ReviewLeaveRequest":                 dto.ReviewLeaveRequest{},
	"ReviewSwapRequest":                  dto.ReviewSwapRequest{},
	"RollbackPlanRequest":                dto.RollbackPlanRequest{},
	"Rule":                               dto.RuleResponse{},
	"SchedulePlan":                       dto.SchedulePlanResponse{},
	"ScheduledShift":                     shiftResponse{},
	"Session":                            SessionResponse{},
	"SetAvailabilityRequest":             dto.SetAvailabilityRequest{},
	"Shift":                              dto.ShiftInstanceResponse{},
	"ShiftAssignment":                    assignmentResponse{},
	"ShiftSlot":                          dto.ShiftSlotResponse{},
	"Store":                              dto.StoreResponse{},
	"StoreException":                     storeExceptionResponse{},
	"SuggestAssignment":                  dto.SuggestAssignmentResponse{},
	"SwapRequest":                        dto.SwapRequestResponse{},
	"UpdateEmployeeQualificationRequest": dto.UpdateEmployeeQualificationRequest{},
	"UpdateEmployeeRequest":              dto.UpdateEmployeeRequest{},
	"UpdateLocaleRequest":                UpdateLocaleRequest{},
	"UpdateQualificationRequest":         dto.UpdateQualificationRequest{},
	"UpdateRuleRequest":                  dto.UpdateRuleRequest{},
	"UpdateShiftRequest":                 dto.UpdateShiftInstanceRequest{},
	"UpdateStoreRequest":                 dto.UpdateStoreRequest{},
	"UpsertWeekTemplateRequest":          dto.UpsertWeekTemplateRequest{},
	"Version":                            versionResponse{},
	"WeekTemplate":                       dto.WeekTemplateResponse{},
}

type obj = map[string]any

// schemaOf describes how encoding/json writes a Go type.
func schemaOf(t reflect.Type, names map[reflect.Type]string, top bool) obj {
	if name, ok := names[t]; ok && !top {
		return obj{"$ref": "#/components/schemas/" + name}
	}
	switch t {
	case reflect.TypeFor[uuid.UUID]():
		return obj{"type": "string", "format": "uuid"}
	case reflect.TypeFor[time.Time]():
		return obj{"type": "string", "format": "date-time"}
	case reflect.TypeFor[json.RawMessage]():
		return obj{}
	}
	switch t.Kind() {
	case reflect.Pointer:
		s := schemaOf(t.Elem(), names, false)
		if _, ref := s["$ref"]; ref {
			s = obj{"allOf": []any{s}}
		}
		s["nullable"] = true
		return s
	case reflect.Struct:
		props, required := obj{}, []any{}
		addFields(t, names, props, &required)
		s := obj{"type": "object", "properties": props}
		if len(required) > 0 {
			s["required"] = required
		}
		return s
	case reflect.Slice, reflect.Array:
		return obj{"type": "array", "items": schemaOf(t.Elem(), names, false)}
	case reflect.Map:
		return obj{"type": "object", "additionalProperties": schemaOf(t.Elem(), names, false)}
	case reflect.String:
		return obj{"type": "string"}
	case reflect.Bool:
		return obj{"type": "boolean"}
	case reflect.Float32, reflect.Float64:
		return obj{"type": "number"}
	case reflect.Interface:
		return obj{}
	default:
		return obj{"type": "integer"}
	}
}

func addFields(t reflect.Type, names map[reflect.Type]string, props obj, required *[]any) {
	for i := range t.NumField() {
		f := t.Field(i)
		tag := strings.Split(f.Tag.Get("json"), ",")
		if f.Anonymous && tag[0] == "" {
			addFields(f.Type, names, props, required)
			continue
		}
		if tag[0] == "-" || !f.IsExported() {
			continue
		}
		name := tag[0]
		if name == "" {
			name = f.Name
		}
		props[name] = schemaOf(f.Type, names, false)
		// A request needs the fields bound as required; a response always has
		// every field that is not omitempty.
		must := !strings.Contains(f.Tag.Get("json"), "omitempty")
		if strings.HasSuffix(t.Name(), "Request") {
			must = strings.Contains(f.Tag.Get("binding"), "required")
		}
		if must {
			*required = append(*required, name)
		}
	}
}

// The spec is written by hand; this keeps its schemas equal to the Go types.
// Descriptions are free text and not compared.
func TestOpenAPI_SchemasMatchGoTypes(t *testing.T) {
	doc, err := openapi3.NewLoader().LoadFromData(apispec.Spec())
	require.NoError(t, err)
	names := map[reflect.Type]string{}
	for name, v := range specSchemas {
		names[reflect.TypeOf(v)] = name
	}
	for name, v := range specSchemas {
		want, err := json.MarshalIndent(schemaOf(reflect.TypeOf(v), names, true), "", "  ")
		require.NoError(t, err)
		ref := doc.Components.Schemas[name]
		if ref == nil {
			t.Errorf("schema %s is missing from openapi.yaml, want:\n%s", name, want)
			continue
		}
		raw, err := json.Marshal(ref.Value)
		require.NoError(t, err)
		var got any
		require.NoError(t, json.Unmarshal(raw, &got))
		dropDescriptions(got)
		gotJSON, err := json.Marshal(got)
		require.NoError(t, err)
		require.JSONEq(t, string(want), string(gotJSON), "schema %s differs from its Go type (expected = Go)", name)
	}
}

func dropDescriptions(v any) {
	switch v := v.(type) {
	case map[string]any:
		if _, isText := v["description"].(string); isText {
			delete(v, "description")
		}
		for _, c := range v {
			dropDescriptions(c)
		}
	case []any:
		for _, c := range v {
			dropDescriptions(c)
		}
	}
}

// The audit log sends the stored JSON itself. It used to be base64 text, which
// the admin page showed as is.
func TestAuditLogResponse_PayloadIsJSON(t *testing.T) {
	b, err := json.Marshal(toAuditLogResponse(&service.AuditLogEntry{AuditLog: &model.AuditLog{After: []byte(`{"name":"Ann"}`)}}))
	require.NoError(t, err)
	require.Contains(t, string(b), `"after":{"name":"Ann"}`)
	require.NotContains(t, string(b), `"before"`)
}
