# Database Migrations Guide

## Overview

This project uses a manual migration approach for better control and safety in production environments.

## Migration Commands

### 1. Manual Migration Tool

Use the dedicated migration command for running migrations:

```bash
# Run all pending migrations
go run ./cmd/migrate -up

# Show help
go run ./cmd/migrate -help
```

### 2. Direct SQL Migration

For the new payout fields, run this SQL directly:

```bash
# Using psql
PGPASSWORD=your_password psql -h your_host -p 5432 -U your_user -d your_db -f migrations/add_payout_fields.sql

# Or using the environment variables
PGPASSWORD=$DB_PASSWORD psql -h $DB_HOST -p $DB_PORT -U $DB_USER -d $DB_NAME -f migrations/add_payout_fields.sql
```

### 3. Server-Based Migrations (Not Recommended)

Only for development, you can enable automatic migrations on server start:

```bash
# Set in .env file
RUN_MIGRATIONS=true

# Or as environment variable
RUN_MIGRATIONS=true go run ./cmd/api
```

## Migration Files

### Current Migrations

1. **add_payout_fields.sql** - Adds new payout method fields to withdrawal_requests table
   - Adds `payout_method` column (bank, mobile_money, paybill)
   - Adds `phone_number` column for mobile money
   - Adds `paybill_number` column for business payments
   - Creates performance indexes

## Best Practices

### Production Deployment

1. **Never run migrations automatically** in production
2. **Always backup** your database before running migrations
3. **Test migrations** in staging environment first
4. **Run migrations manually** during maintenance windows

### Development Workflow

```bash
# 1. Create new migration file
touch migrations/your_migration_name.sql

# 2. Write your SQL changes
# 3. Test in development
go run ./cmd/migrate -up

# 4. Commit migration file to version control
git add migrations/your_migration_name.sql
git commit -m "Add migration: your_migration_name"
```

### Rollback Strategy

Currently, rollbacks are manual. For each migration, consider:

1. **Document rollback steps** in comments
2. **Create rollback SQL files** when needed
3. **Test rollback procedures** in staging

Example rollback for payout fields:
```sql
-- Rollback: Remove payout fields
ALTER TABLE withdrawal_requests 
DROP COLUMN IF EXISTS payout_method,
DROP COLUMN IF EXISTS phone_number,
DROP COLUMN IF EXISTS paybill_number;

DROP INDEX IF EXISTS idx_withdrawal_requests_payout_method;
DROP INDEX IF EXISTS idx_withdrawal_requests_status_created;
```

## Troubleshooting

### Migration Fails

1. **Check database connection**
2. **Verify SQL syntax**
3. **Check for existing columns/indexes**
4. **Review database logs**

### Server Won't Start

1. **Disable auto-migrations**: Set `RUN_MIGRATIONS=false`
2. **Run migrations manually**: Use `go run ./cmd/migrate -up`
3. **Check migration status** in database

### Performance Issues

1. **Run migrations during low-traffic periods**
2. **Monitor long-running migrations**
3. **Consider breaking large migrations into smaller chunks**

## Environment Variables

| Variable | Description | Default | Production |
|----------|-------------|---------|------------|
| `RUN_MIGRATIONS` | Auto-run migrations on server start | `false` | `false` |
| `DB_HOST` | Database host | `localhost` | Your DB host |
| `DB_PORT` | Database port | `5432` | Your DB port |
| `DB_USER` | Database user | `postgres` | Your DB user |
| `DB_PASSWORD` | Database password | `postgres` | Your DB password |
| `DB_NAME` | Database name | `event_ticketing` | Your DB name |

## Migration History

Track your migrations in your deployment notes:

```
2025-10-18: add_payout_fields.sql - Added payout method support
           - Adds payout_method, phone_number, paybill_number columns
           - Creates performance indexes
           - Status: ✅ Applied to production
```
