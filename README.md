# Yotzen Services

Backend SaaS multi-tenant escrito en Go, organizado por módulos y separado en capas
HTTP, aplicación/repositorio y plataforma.

## Arquitectura

```text
cmd/api
  main.go                   Arranque HTTP y composición de dependencias

internal/
  modules/
    auth/                   Login, contraseña y JWT
    crud/                   CRUD genérico seguro para las 26 tablas
  platform/
    config/                 Variables de entorno
    database/               Pool pgx/PostgreSQL
    httpserver/             Router HTTP, middleware, respuestas y contexto

database/
  rls.sql                   Políticas Row-Level Security para las tablas tenant
```

La lógica sigue SOLID:

- **S**: repositorio, servicio y handler tienen responsabilidades separadas.
- **O**: las tablas se agregan al registro sin modificar handlers existentes.
- **L**: recursos sustituyen tablas sin romper contratos comunes.
- **I**: repositorio/servicio exponen operaciones CRUD pequeñas.
- **D**: el handler depende de un servicio y no construye SQL.

## Requisitos

- Go 1.23+
- PostgreSQL 15+
- Base y scripts de `database/schemas/database_schema.sql`

## Inicio

```powershell
cd C:\Users\tona_\Desktop\www1\yotzen-services
Copy-Item .env.example .env
go mod tidy
go run ./cmd/api
```

PowerShell no carga automáticamente `.env`. Usa variables de entorno o una herramienta
como `godotenv` antes de producción. Para Docker, proporciona las variables al contenedor.

## Seguridad

- Todas las rutas CRUD requieren `Authorization: Bearer <token>`.
- Las 19 tablas tenant requieren `X-Tenant-ID: <uuid>`.
- El identificador se establece como `app.current_tenant_id` en una transacción.
- El repositorio obtiene dinámicamente las columnas reales desde `information_schema`,
  por lo que no acepta nombres de campo arbitrarios.
- Los payloads JSON se codifican como JSON para campos `jsonb`.
- Las tablas con `deleted_at` hacen borrado lógico.

Ejecuta `database/rls.sql` después del esquema base para reforzar aislamiento en PostgreSQL.

## Login

```http
POST /api/v1/auth/login
Content-Type: application/json

{
  "email": "admin@yotzen.local",
  "password": "password"
}
```

Respuesta:

```json
{
  "data": {
    "access_token": "<jwt>",
    "expires_at": "<timestamp>",
    "user": {},
    "tenants": []
  }
}
```

## CRUD

Todas las rutas usan la forma:

```text
GET    /api/v1/{schema}/{table}?limit=50&offset=0&q=texto
GET    /api/v1/{schema}/{table}/{id}
POST   /api/v1/{schema}/{table}
PUT    /api/v1/{schema}/{table}/{id}
PATCH  /api/v1/{schema}/{table}/{id}
DELETE /api/v1/{schema}/{table}/{id}
```

Las tablas registradas son las 26 tablas reales:

```text
users:       profiles, auth_identities, security_settings, user_sessions,
             user_preferences
tenants:     organizations, roles, members, invitations
billing:     plans, subscriptions, invoices, payment_methods
catalog:     categories, products, product_variants
inventory:   warehouses, stock_levels, stock_movements, stock_adjustments
sales:       customers, orders, order_items, order_payments
audit:       activity_logs, security_events
```

Ejemplo:

```http
GET /api/v1/catalog/products?limit=20&offset=0&q=mac
Authorization: Bearer <jwt>
X-Tenant-ID: <tenant-uuid>
```

## Comandos

```powershell
go mod tidy
go fmt ./...
go vet ./...
go test ./...
go run ./cmd/api
```

Docker:

```powershell
docker build -t yotzen-services .
docker run --env-file .env -p 8080:8080 yotzen-services
```
