package crud

type Resource struct {
	Schema       string
	Table        string
	TenantScoped bool
	SoftDelete   bool
}

func (r Resource) QualifiedName() string {
	return r.Schema + "." + r.Table
}

func (r Resource) TenantColumn() string {
	return "tenant_id"
}
