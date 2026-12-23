package oceanbase

import (
	"database/sql/driver"
	"errors"
	"strings"
	"testing"
)

const oracleTableTypeSQL = "SELECT t.owner, t.table_name, 'BASE TABLE', c.comments FROM all_tables t" +
	" LEFT JOIN all_tab_comments c ON c.owner = t.owner AND c.table_name = t.table_name" +
	" WHERE t.owner = ? AND t.table_name = ?"

func TestOracleAddColumn(t *testing.T) {
	db, _, pool := openOracleWithFakeDB(t)
	m := db.Migrator().(*oracleMigrator)
	if err := m.AddColumn(&oracleMigrationRow{}, "Name"); err != nil {
		t.Fatalf("AddColumn: %v", err)
	}
	execs := pool.server.recordedExecs()
	if len(execs) != 1 || !strings.Contains(execs[0], `ALTER TABLE "ORACLE_MIGRATION_ROWS" ADD "NAME" VARCHAR2(64)`) {
		t.Fatalf("AddColumn execs = %v", execs)
	}

	otherDB, otherDialector, otherPool := openOracleWithFakeDB(t)
	otherDialector.ServerVersion = "0.0.0"
	other := otherDB.Migrator().(*oracleMigrator)
	if err := other.AddColumn(&oracleMigrationRow{}, "Name"); !errors.Is(err, ErrIdentityUnsupported) {
		t.Fatalf("AddColumn on unverified version error = %v, want ErrIdentityUnsupported", err)
	}
	if execs := otherPool.server.recordedExecs(); len(execs) != 0 {
		t.Fatalf("rejected AddColumn executed DDL: %v", execs)
	}
}

func TestOracleTableType(t *testing.T) {
	db, _, pool := openOracleWithFakeDB(t)
	m := db.Migrator().(*oracleMigrator)
	pool.server.reply(oracleCurrentSchemaSQL, "TEST")
	pool.server.replyRows(oracleTableTypeSQL, []string{"OWNER", "TABLE_NAME", "TYPE", "COMMENTS"}, [][]driver.Value{
		{"TEST", "ORACLE_MIGRATION_ROWS", "BASE TABLE", "migration rows"},
	})
	tableType, err := m.TableType(&oracleMigrationRow{})
	if err != nil {
		t.Fatalf("TableType: %v", err)
	}
	if tableType.Schema() != "TEST" || tableType.Name() != "ORACLE_MIGRATION_ROWS" || tableType.Type() != "BASE TABLE" {
		t.Fatalf("TableType = schema %q name %q type %q", tableType.Schema(), tableType.Name(), tableType.Type())
	}
	if comment, ok := tableType.Comment(); !ok || comment != "migration rows" {
		t.Fatalf("TableType comment = %q, %v", comment, ok)
	}
}

func TestOracleHasConstraint(t *testing.T) {
	db, _, pool := openOracleWithFakeDB(t)
	m := db.Migrator().(*oracleMigrator)
	pool.server.reply(oracleCurrentSchemaSQL, "TEST")
	pool.server.reply(oracleHasConstraintSQL, "1")
	if !m.HasConstraint(&oracleMigrationRow{}, "named_constraint") {
		t.Fatal("HasConstraint = false with count 1")
	}
	pool.server.reply(oracleHasConstraintSQL, "0")
	if m.HasConstraint(&oracleMigrationRow{}, "missing_constraint") {
		t.Fatal("HasConstraint = true with count 0")
	}
}
