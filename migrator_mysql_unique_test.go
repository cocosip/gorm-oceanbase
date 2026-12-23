package oceanbase

import (
	"database/sql"
	"database/sql/driver"
	"errors"
	"strings"
	"testing"

	"gorm.io/gorm/migrator"
)

type mysqlUniqueRow struct {
	ID    uint   `gorm:"primaryKey"`
	Email string `gorm:"size:128;unique"`
	Site  string `gorm:"size:64;uniqueIndex:idx_site"`
	Name  string `gorm:"size:64"`
}

func (mysqlUniqueRow) TableName() string { return "mysql_unique_rows" }

func mysqlColumnTypeWithUnique(unique bool) migrator.ColumnType {
	return migrator.ColumnType{UniqueValue: sql.NullBool{Bool: unique, Valid: true}}
}

func replyMySQLUniqueIndexes(pool *fakePool, constraintRows [][]driver.Value) {
	replyMySQLCurrentDatabase(pool, "testdb", "testdb")
	pool.server.replyRows(mysqlIndexSQL, strings.Split(mysqlIndexColumns, ","), constraintRows)
}

func TestMySQLMigrateColumnUniqueSkipsUnknownAndPrimary(t *testing.T) {
	db, m, pool := openMySQLMigrationDB(t)
	stmt := parseTestStatement(t, db, &mysqlUniqueRow{})
	stmt.Schema.ParseIndexes()

	if err := m.MigrateColumnUnique(&mysqlUniqueRow{}, stmt.Schema.FieldsByDBName["email"], migrator.ColumnType{}); err != nil {
		t.Fatalf("MigrateColumnUnique without unique metadata: %v", err)
	}
	if err := m.MigrateColumnUnique(&mysqlUniqueRow{}, stmt.Schema.FieldsByDBName["id"], mysqlColumnTypeWithUnique(true)); err != nil {
		t.Fatalf("MigrateColumnUnique primary key: %v", err)
	}
	if queries := pool.server.recordedQueries(); len(queries) != 1 || queries[0] != "SELECT OB_VERSION()" {
		t.Fatalf("early returns queried the database: %v", queries)
	}
	if execs := pool.server.recordedExecs(); len(execs) != 0 {
		t.Fatalf("early returns executed DDL: %v", execs)
	}
}

func TestMySQLMigrateColumnUniqueDropsRedundantIndexesAndAddsConstraint(t *testing.T) {
	db, m, pool := openMySQLMigrationDB(t)
	stmt := parseTestStatement(t, db, &mysqlUniqueRow{})
	stmt.Schema.ParseIndexes()
	field := stmt.Schema.FieldsByDBName["email"]
	constraint := db.NamingStrategy.UniqueName(stmt.Table, field.DBName)
	if constraint == "" {
		t.Fatal("naming strategy returned an empty unique constraint name")
	}

	replyMySQLUniqueIndexes(pool, [][]driver.Value{
		{"mysql_unique_rows", "email", "legacy_email_uniq", int64(0)},
		{"mysql_unique_rows", "email", constraint, int64(0)},
		{"mysql_unique_rows", "email", "idx_email_plain", int64(1)},
		{"mysql_unique_rows", "email", "idx_email_multi", int64(0)},
		{"mysql_unique_rows", "name", "idx_email_multi", int64(0)},
		{"mysql_unique_rows", "name", "idx_name_uniq", int64(0)},
	})
	pool.server.reply(mysqlHasConstraintSQL, "0")

	if err := m.MigrateColumnUnique(&mysqlUniqueRow{}, field, mysqlColumnTypeWithUnique(true)); err != nil {
		t.Fatalf("MigrateColumnUnique: %v", err)
	}
	execs := pool.server.recordedExecs()
	if len(execs) != 2 {
		t.Fatalf("MigrateColumnUnique execs = %v", execs)
	}
	if execs[0] != "DROP INDEX `legacy_email_uniq` ON `mysql_unique_rows`" {
		t.Fatalf("redundant unique index drop SQL = %q", execs[0])
	}
	wantAdd := "ALTER TABLE `mysql_unique_rows` ADD CONSTRAINT `" + constraint + "` UNIQUE (`email`)"
	if execs[1] != wantAdd {
		t.Fatalf("add unique constraint SQL = %q, want %q", execs[1], wantAdd)
	}
}

func TestMySQLMigrateColumnUniqueExistingConstraint(t *testing.T) {
	db, m, pool := openMySQLMigrationDB(t)
	stmt := parseTestStatement(t, db, &mysqlUniqueRow{})
	stmt.Schema.ParseIndexes()
	field := stmt.Schema.FieldsByDBName["email"]
	replyMySQLUniqueIndexes(pool, nil)
	pool.server.reply(mysqlHasConstraintSQL, "1")

	if err := m.MigrateColumnUnique(&mysqlUniqueRow{}, field, mysqlColumnTypeWithUnique(true)); err != nil {
		t.Fatalf("MigrateColumnUnique: %v", err)
	}
	if execs := pool.server.recordedExecs(); len(execs) != 0 {
		t.Fatalf("existing constraint executed DDL: %v", execs)
	}
}

func TestMySQLMigrateColumnUniqueWhenColumnIsNotUnique(t *testing.T) {
	db, m, pool := openMySQLMigrationDB(t)
	stmt := parseTestStatement(t, db, &mysqlUniqueRow{})
	stmt.Schema.ParseIndexes()
	emailField := stmt.Schema.FieldsByDBName["email"]
	siteField := stmt.Schema.FieldsByDBName["site"]

	if err := m.MigrateColumnUnique(&mysqlUniqueRow{}, emailField, mysqlColumnTypeWithUnique(false)); err != nil {
		t.Fatalf("MigrateColumnUnique non-unique column with unique tag: %v", err)
	}
	replyMySQLCurrentDatabase(pool, "testdb", "testdb")
	pool.server.reply(mysqlHasIndexSQL, "0")
	if err := m.MigrateColumnUnique(&mysqlUniqueRow{}, siteField, mysqlColumnTypeWithUnique(false)); err != nil {
		t.Fatalf("MigrateColumnUnique non-unique column with unique index: %v", err)
	}
	execs := pool.server.recordedExecs()
	if len(execs) != 2 {
		t.Fatalf("MigrateColumnUnique non-unique execs = %v", execs)
	}
	if !strings.Contains(execs[0], "ADD CONSTRAINT `uni_mysql_unique_rows_email` UNIQUE (`email`)") {
		t.Fatalf("email constraint SQL = %q", execs[0])
	}
	if execs[1] != "CREATE UNIQUE INDEX `idx_site` ON `mysql_unique_rows`(`site`)" {
		t.Fatalf("site unique index SQL = %q", execs[1])
	}
}

func TestMySQLMigrateColumnUniqueDropsObsoleteConstraint(t *testing.T) {
	db, m, pool := openMySQLMigrationDB(t)
	stmt := parseTestStatement(t, db, &mysqlUniqueRow{})
	stmt.Schema.ParseIndexes()
	field := stmt.Schema.FieldsByDBName["site"]
	replyMySQLUniqueIndexes(pool, nil)
	pool.server.reply(mysqlHasConstraintSQL, "1")
	pool.server.reply(mysqlHasIndexSQL, "1")

	if err := m.MigrateColumnUnique(&mysqlUniqueRow{}, field, mysqlColumnTypeWithUnique(true)); err != nil {
		t.Fatalf("MigrateColumnUnique: %v", err)
	}
	execs := pool.server.recordedExecs()
	if len(execs) != 2 ||
		execs[0] != "ALTER TABLE `mysql_unique_rows` DROP INDEX `uni_mysql_unique_rows_site`" ||
		execs[1] != "CREATE UNIQUE INDEX `idx_site` ON `mysql_unique_rows`(`site`)" {
		t.Fatalf("obsolete constraint execs = %v", execs)
	}
}

func TestMySQLMigrateColumnUniqueCreatesMissingUniqueIndex(t *testing.T) {
	db, m, pool := openMySQLMigrationDB(t)
	stmt := parseTestStatement(t, db, &mysqlUniqueRow{})
	stmt.Schema.ParseIndexes()
	field := stmt.Schema.FieldsByDBName["site"]
	replyMySQLUniqueIndexes(pool, nil)
	pool.server.reply(mysqlHasConstraintSQL, "0")
	pool.server.reply(mysqlHasIndexSQL, "0")

	if err := m.MigrateColumnUnique(&mysqlUniqueRow{}, field, mysqlColumnTypeWithUnique(true)); err != nil {
		t.Fatalf("MigrateColumnUnique: %v", err)
	}
	execs := pool.server.recordedExecs()
	if len(execs) != 1 || execs[0] != "CREATE UNIQUE INDEX `idx_site` ON `mysql_unique_rows`(`site`)" {
		t.Fatalf("missing unique index execs = %v", execs)
	}
}

func TestMySQLMigrateColumnUniqueErrors(t *testing.T) {
	db, m, pool := openMySQLMigrationDB(t)
	stmt := parseTestStatement(t, db, &mysqlUniqueRow{})
	stmt.Schema.ParseIndexes()
	field := stmt.Schema.FieldsByDBName["email"]

	replyMySQLCurrentDatabase(pool, "testdb", "testdb")
	errIndexes := errors.New("index metadata unavailable")
	pool.server.replyError(mysqlIndexSQL, errIndexes)
	if err := m.MigrateColumnUnique(&mysqlUniqueRow{}, field, mysqlColumnTypeWithUnique(true)); !errors.Is(err, errIndexes) {
		t.Fatalf("GetIndexes error = %v, want %v", err, errIndexes)
	}

	replyMySQLUniqueIndexes(pool, nil)
	pool.server.reply(mysqlHasConstraintSQL, "0")
	errAdd := errors.New("add constraint rejected")
	pool.server.replyExecError("ALTER TABLE `mysql_unique_rows` ADD CONSTRAINT `uni_mysql_unique_rows_email` UNIQUE (`email`)", errAdd)
	if err := m.MigrateColumnUnique(&mysqlUniqueRow{}, field, mysqlColumnTypeWithUnique(true)); !errors.Is(err, errAdd) {
		t.Fatalf("CreateConstraint error = %v, want %v", err, errAdd)
	}

	replyMySQLUniqueIndexes(pool, nil)
	pool.server.reply(mysqlHasConstraintSQL, "1")
	errDrop := errors.New("drop redundant index rejected")
	pool.server.replyExecError("DROP INDEX `legacy_email_uniq` ON `mysql_unique_rows`", errDrop)
	pool.server.replyRows(mysqlIndexSQL, strings.Split(mysqlIndexColumns, ","), [][]driver.Value{
		{"mysql_unique_rows", "email", "legacy_email_uniq", int64(0)},
	})
	if err := m.MigrateColumnUnique(&mysqlUniqueRow{}, field, mysqlColumnTypeWithUnique(true)); !errors.Is(err, errDrop) {
		t.Fatalf("DropIndex error = %v, want %v", err, errDrop)
	}
}
