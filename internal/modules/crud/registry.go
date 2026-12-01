package crud

func AllResources() []Resource {
	return []Resource{
		// tenants
		{Schema: "tenants", Table: "organizations", SoftDelete: true},
		{Schema: "tenants", Table: "roles", TenantScoped: true},
		{Schema: "tenants", Table: "members", TenantScoped: true},
		{Schema: "tenants", Table: "invitations", TenantScoped: true},
		// billing
		{Schema: "billing", Table: "plans"},
		{Schema: "billing", Table: "subscriptions", TenantScoped: true},
		{Schema: "billing", Table: "invoices", TenantScoped: true},
		{Schema: "billing", Table: "payment_methods", TenantScoped: true, SoftDelete: true},
		// catalog
		{Schema: "catalog", Table: "categories", TenantScoped: true, SoftDelete: true},
		{Schema: "catalog", Table: "products", TenantScoped: true, SoftDelete: true},
		{Schema: "catalog", Table: "product_variants", TenantScoped: true, SoftDelete: true},
		// inventory
		{Schema: "inventory", Table: "warehouses", TenantScoped: true, SoftDelete: true},
		{Schema: "inventory", Table: "stock_levels", TenantScoped: true},
		{Schema: "inventory", Table: "stock_movements", TenantScoped: true},
		{Schema: "inventory", Table: "stock_adjustments", TenantScoped: true},
		// sales
		{Schema: "sales", Table: "customers", TenantScoped: true, SoftDelete: true},
		{Schema: "sales", Table: "orders", TenantScoped: true, SoftDelete: true},
		{Schema: "sales", Table: "order_items", TenantScoped: true},
		{Schema: "sales", Table: "order_payments", TenantScoped: true},
		// audit
		{Schema: "audit", Table: "activity_logs", TenantScoped: true},
		{Schema: "audit", Table: "security_events", TenantScoped: true},
	}
}
