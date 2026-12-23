package career

import (
	"strings"
	"testing"
)

func TestDiscoveryToolValidation(t *testing.T) {
	var call toolCall
	call.ID = "search"
	call.Type = "function"
	call.Function.Name = "queue_discovery"
	call.Function.Arguments = `{"location":" Bangalore ","workplace":"Remote"}`
	base := DefaultFilters()
	base.IncludeUnknownDate = true
	filters, err := discoveryToolFilters(call, base)
	if err != nil || filters.Location != "Bangalore" || filters.Workplace != "Remote" || filters.MinYears != 2 || filters.MaxYears != 3 || !filters.IncludeUnknownDate {
		t.Fatal("filters changed unexpectedly", filters, err)
	}
	for _, args := range []string{`{"minYears":0}`, `{"workplace":"anything"}`, `{"location":"x"}{}`, `null`, `{"location":"\u0000"}`} {
		call.Function.Arguments = args
		if _, err := discoveryToolFilters(call, base); err == nil {
			t.Fatal("invalid tool arguments accepted", args)
		}
	}
	service := New(nil)
	call.Function.Arguments = "{}"
	if result := service.discoveryToolResult(t.Context(), call, nil); !strings.Contains(result, "not authorized") {
		t.Fatal("unapproved discovery", result)
	}
	if result := service.discoveryToolResult(t.Context(), call, &base); !strings.Contains(result, "not available") {
		t.Fatal("disabled discovery", result)
	}
}
