-- Tenant isolation policies. Run after database_schema.sql.
\set ON_ERROR_STOP on

DO $$
DECLARE table_name text;
BEGIN
	FOREACH table_name IN ARRAY ARRAY[
		'tenants.roles','tenants.members','tenants.invitations',
		'billing.subscriptions','billing.invoices','billing.payment_methods',
		'catalog.categories','catalog.products','catalog.product_variants',
		'inventory.warehouses','inventory.stock_levels','inventory.stock_movements','inventory.stock_adjustments',
		'sales.customers','sales.orders','sales.order_items','sales.order_payments',
		'audit.activity_logs','audit.security_events'
	] LOOP
		EXECUTE format('ALTER TABLE %s ENABLE ROW LEVEL SECURITY', table_name);
		EXECUTE format('ALTER TABLE %s FORCE ROW LEVEL SECURITY', table_name);
	END LOOP;
END $$;

DROP POLICY IF EXISTS tenant_roles_policy ON tenants.roles;
DROP POLICY IF EXISTS tenant_members_policy ON tenants.members;
DROP POLICY IF EXISTS tenant_invitations_policy ON tenants.invitations;
DROP POLICY IF EXISTS tenant_subscriptions_policy ON billing.subscriptions;
DROP POLICY IF EXISTS tenant_invoices_policy ON billing.invoices;
DROP POLICY IF EXISTS tenant_payment_methods_policy ON billing.payment_methods;
DROP POLICY IF EXISTS tenant_categories_policy ON catalog.categories;
DROP POLICY IF EXISTS tenant_products_policy ON catalog.products;
DROP POLICY IF EXISTS tenant_product_variants_policy ON catalog.product_variants;
DROP POLICY IF EXISTS tenant_warehouses_policy ON inventory.warehouses;
DROP POLICY IF EXISTS tenant_stock_levels_policy ON inventory.stock_levels;
DROP POLICY IF EXISTS tenant_stock_movements_policy ON inventory.stock_movements;
DROP POLICY IF EXISTS tenant_stock_adjustments_policy ON inventory.stock_adjustments;
DROP POLICY IF EXISTS tenant_customers_policy ON sales.customers;
DROP POLICY IF EXISTS tenant_orders_policy ON sales.orders;
DROP POLICY IF EXISTS tenant_order_items_policy ON sales.order_items;
DROP POLICY IF EXISTS tenant_order_payments_policy ON sales.order_payments;
DROP POLICY IF EXISTS tenant_activity_logs_policy ON audit.activity_logs;
DROP POLICY IF EXISTS tenant_security_events_policy ON audit.security_events;

CREATE POLICY tenant_roles_policy ON tenants.roles USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_members_policy ON tenants.members USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_invitations_policy ON tenants.invitations USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_subscriptions_policy ON billing.subscriptions USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_invoices_policy ON billing.invoices USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_payment_methods_policy ON billing.payment_methods USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_categories_policy ON catalog.categories USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_products_policy ON catalog.products USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_product_variants_policy ON catalog.product_variants USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_warehouses_policy ON inventory.warehouses USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_stock_levels_policy ON inventory.stock_levels USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_stock_movements_policy ON inventory.stock_movements USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_stock_adjustments_policy ON inventory.stock_adjustments USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_customers_policy ON sales.customers USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_orders_policy ON sales.orders USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_order_items_policy ON sales.order_items USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_order_payments_policy ON sales.order_payments USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_activity_logs_policy ON audit.activity_logs USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
CREATE POLICY tenant_security_events_policy ON audit.security_events USING (tenant_id::text = current_setting('app.current_tenant_id', true)) WITH CHECK (tenant_id::text = current_setting('app.current_tenant_id', true));
