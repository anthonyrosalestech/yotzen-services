package crud

import "testing"

func TestAllResourcesContainsEveryDatabaseTable(t *testing.T) {
	resources := AllResources()
	if len(resources) != 21 {
		t.Fatalf("expected 21 non-sensitive CRUD resources, got %d", len(resources))
	}

	seen := make(map[string]bool, len(resources))
	for _, resource := range resources {
		name := resource.QualifiedName()
		if seen[name] {
			t.Fatalf("duplicate resource: %s", name)
		}
		seen[name] = true
	}
}

func TestTenantScopedResourcesRequireTenant(t *testing.T) {
	resources := AllResources()
	scoped := 0
	for _, resource := range resources {
		if resource.TenantScoped {
			scoped++
		}
	}
	if scoped != 19 {
		t.Fatalf("expected 19 tenant-scoped resources, got %d", scoped)
	}
}
