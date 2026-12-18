package postgres

import (
	"errors"
	"fmt"

	"github.com/lib/pq"
)

const (
	CREATE_DB               = `CREATE DATABASE "%s"`
	CREATE_SCHEMA           = `CREATE SCHEMA IF NOT EXISTS "%s" AUTHORIZATION "%s"`
	CREATE_EXTENSION        = `CREATE EXTENSION IF NOT EXISTS "%s"`
	ALTER_DB_OWNER          = `ALTER DATABASE "%s" OWNER TO "%s"`
	REASSIGN_DB_OWNER       = `REASSIGN OWNED BY "%s" TO "%s"`
	DROP_DATABASE           = `DROP DATABASE "%s"`
	GRANT_USAGE_SCHEMA      = `GRANT USAGE ON SCHEMA "%s" TO "%s"`
	GRANT_CREATE_TABLE      = `GRANT CREATE ON SCHEMA "%s" TO "%s"`
	GRANT_ALL_TABLES        = `GRANT %s ON ALL TABLES IN SCHEMA "%s" TO "%s"`
	DEFAULT_PRIVS_SCHEMA    = `ALTER DEFAULT PRIVILEGES FOR ROLE "%s" IN SCHEMA "%s" GRANT %s ON TABLES TO "%s"`
	GRANT_ALL_FUNCTIONS     = `GRANT %s ON ALL FUNCTIONS IN SCHEMA "%s" TO "%s"`
	DEFAULT_PRIVS_FUNCTIONS = `ALTER DEFAULT PRIVILEGES FOR ROLE "%s" IN SCHEMA "%s" GRANT %s ON FUNCTIONS TO "%s"`
	GRANT_ALL_SEQUENCES     = `GRANT %s ON ALL SEQUENCES IN SCHEMA "%s" TO "%s"`
	DEFAULT_PRIVS_SEQUENCES = `ALTER DEFAULT PRIVILEGES FOR ROLE "%s" IN SCHEMA "%s" GRANT %s ON SEQUENCES TO "%s"`
	REVOKE_CONNECT          = `REVOKE CONNECT ON DATABASE "%s" FROM public`
	TERMINATE_BACKEND       = `SELECT pg_terminate_backend(pg_stat_activity.pid) FROM pg_stat_activity	WHERE pg_stat_activity.datname = '%s' AND pid <> pg_backend_pid()`
	GET_DB_OWNER            = `SELECT pg_catalog.pg_get_userbyid(d.datdba) FROM pg_catalog.pg_database d WHERE d.datname = '%s'`
	GRANT_CREATE_SCHEMA     = `GRANT CREATE ON DATABASE "%s" TO "%s"`
	GRANT_CONNECT           = `GRANT CONNECT ON DATABASE "%s" TO "%s"`
)

func (c *pg) CreateDB(dbname, role string) error {
	_, err := c.db.Exec(fmt.Sprintf(CREATE_DB, dbname))
	if err != nil {
		// eat DUPLICATE DATABASE ERROR
		if err.(*pq.Error).Code != "42P04" {
			return err
		}
	}

	_, err = c.db.Exec(fmt.Sprintf(ALTER_DB_OWNER, dbname, role))
	if err != nil {
		return err
	}

	_, err = c.db.Exec(fmt.Sprintf(GRANT_CREATE_SCHEMA, dbname, role))
	if err != nil {
		return err
	}
	return nil
}

// ErrNotReady is wrapped by statements that reference a database or a role that
// does not exist yet, so that callers can retry later instead of treating it as
// a failure.
var ErrNotReady = errors.New("database or role does not exist yet")

// IsNotReady reports whether err was caused by a database or a role that does
// not exist yet.
func IsNotReady(err error) bool {
	return errors.Is(err, ErrNotReady)
}

// connectError classifies the errors GRANT CONNECT can return in the steady
// state: a database or a role that does not exist yet, which is reported as
// ErrNotReady, and an operator role that is not allowed to grant the privilege,
// which is reported with a hint about what is missing.
func connectError(err error) error {
	var pqErr *pq.Error
	if !errors.As(err, &pqErr) {
		return err
	}

	switch pqErr.Code {
	case "3D000", "42704": // invalid_catalog_name, undefined_object
		return fmt.Errorf("%w: %s", ErrNotReady, pqErr.Message)
	case "42501": // insufficient_privilege
		return fmt.Errorf("%s: the operator role must own the database, be a member of its owner, or hold CONNECT with grant option: %w", pqErr.Message, err)
	}

	return err
}

// GrantConnect grants the CONNECT privilege on the given database to the given
// role, so that the role can open a connection even when CONNECT is not granted
// to PUBLIC (CloudNativePG 1.31+ revokes it on the databases it creates).
//
// The grant is idempotent. A database or role that does not exist yet is
// reported as ErrNotReady so that the caller can retry later, instead of being
// treated as a failure or silently dropped.
func (c *pg) GrantConnect(dbname, role string) error {
	if dbname == "" || role == "" {
		return nil
	}

	_, err := c.db.Exec(fmt.Sprintf(GRANT_CONNECT, dbname, role))
	if err == nil {
		return nil
	}

	err = connectError(err)
	if IsNotReady(err) {
		c.log.Info(fmt.Sprintf("Postponed CONNECT grant on database %s to %s: %s", dbname, role, err.Error()))
	}

	return err
}

// reconcile the desired owner of the database
func (c *pg) AlterDatabaseOwner(dbname, owner string) error {
	if owner == "" {
		return nil
	}
	_, err := c.db.Exec(fmt.Sprintf(ALTER_DB_OWNER, dbname, owner))
	return err
}

func (c *pg) ReassignDatabaseOwner(dbName, currentOwner, newOwner string) error {
	if currentOwner == "" || newOwner == "" || currentOwner == newOwner {
		return nil
	}

	tmpDb, err := c.getConnection(dbName)
	if err != nil {
		return err
	}
	defer tmpDb.Close()

	_, err = tmpDb.Exec(fmt.Sprintf(REASSIGN_DB_OWNER, currentOwner, newOwner))
	if err != nil {
		if pqErr, ok := err.(*pq.Error); ok && pqErr.Code == "42704" {
			return nil
		}
		return err
	}
	return nil
}

func (c *pg) CreateSchema(db, role, schema string) error {
	tmpDb, err := c.getConnection(db)
	if err != nil {
		return err
	}
	defer tmpDb.Close()

	_, err = tmpDb.Exec(fmt.Sprintf(CREATE_SCHEMA, schema, role))
	if err != nil {
		return err
	}
	return nil
}

func (c *pg) DropDatabase(database string) error {
	_, err := c.db.Exec(fmt.Sprintf(REVOKE_CONNECT, database))
	// Error code 3D000 is returned if database doesn't exist
	if err != nil && err.(*pq.Error).Code != "3D000" {
		return err
	}

	_, err = c.db.Exec(fmt.Sprintf(TERMINATE_BACKEND, database))
	// Error code 3D000 is returned if database doesn't exist
	if err != nil && err.(*pq.Error).Code != "3D000" {
		return err
	}
	_, err = c.db.Exec(fmt.Sprintf(DROP_DATABASE, database))
	// Error code 3D000 is returned if database doesn't exist
	if err != nil && err.(*pq.Error).Code != "3D000" {
		return err
	}

	c.log.Info(fmt.Sprintf("Dropped database %s", database))

	return nil
}

func (c *pg) CreateExtension(db, extension string) error {
	tmpDb, err := c.getConnection(db)
	if err != nil {
		return err
	}
	defer tmpDb.Close()

	_, err = tmpDb.Exec(fmt.Sprintf(CREATE_EXTENSION, extension))
	if err != nil {
		return err
	}
	return nil
}

func (c *pg) SetSchemaPrivileges(schemaPrivileges PostgresSchemaPrivileges) error {
	tmpDb, err := c.getConnection(schemaPrivileges.DB)
	if err != nil {
		return err
	}
	defer tmpDb.Close()

	// Grant role usage on schema
	_, err = tmpDb.Exec(fmt.Sprintf(GRANT_USAGE_SCHEMA, schemaPrivileges.Schema, schemaPrivileges.Role))
	if err != nil {
		return err
	}

	// Grant role privs on existing tables in schema
	_, err = tmpDb.Exec(fmt.Sprintf(GRANT_ALL_TABLES, schemaPrivileges.Privs, schemaPrivileges.Schema, schemaPrivileges.Role))
	if err != nil {
		return err
	}

	// Grant role privs on future tables in schema
	_, err = tmpDb.Exec(fmt.Sprintf(DEFAULT_PRIVS_SCHEMA, schemaPrivileges.CreatorRole, schemaPrivileges.Schema, schemaPrivileges.Privs, schemaPrivileges.Role))
	if err != nil {
		return err
	}

	if schemaPrivileges.SequencePrivs != "" {
		// Grant role privs on existing sequences in schema
		_, err = tmpDb.Exec(fmt.Sprintf(GRANT_ALL_SEQUENCES, schemaPrivileges.SequencePrivs, schemaPrivileges.Schema, schemaPrivileges.Role))
		if err != nil {
			return err
		}

		// Grant role privs on future sequences in schema
		_, err = tmpDb.Exec(fmt.Sprintf(DEFAULT_PRIVS_SEQUENCES, schemaPrivileges.CreatorRole, schemaPrivileges.Schema, schemaPrivileges.SequencePrivs, schemaPrivileges.Role))
		if err != nil {
			return err
		}
	}

	if schemaPrivileges.FunctionPrivs != "" {
		// Grant role privs on existing functions in schema
		_, err = tmpDb.Exec(fmt.Sprintf(GRANT_ALL_FUNCTIONS, schemaPrivileges.FunctionPrivs, schemaPrivileges.Schema, schemaPrivileges.Role))
		if err != nil {
			return err
		}

		// Grant role privs on future functions in schema
		_, err = tmpDb.Exec(fmt.Sprintf(DEFAULT_PRIVS_FUNCTIONS, schemaPrivileges.CreatorRole, schemaPrivileges.Schema, schemaPrivileges.FunctionPrivs, schemaPrivileges.Role))
		if err != nil {
			return err
		}
	}

	// Grant role usage on schema if createSchema
	if schemaPrivileges.CreateSchema {
		_, err = tmpDb.Exec(fmt.Sprintf(GRANT_CREATE_TABLE, schemaPrivileges.Schema, schemaPrivileges.Role))
		if err != nil {
			return err
		}
	}

	return nil
}
