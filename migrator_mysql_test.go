package oceanbase

import (
	"errors"
	"strings"
	"testing"

	ob "github.com/cocosip/go-oceanbase"
	"gorm.io/gorm"
)

type mysqlMigrationUser struct {
	ID      uint   `gorm:"primaryKey"`
	Name    string `gorm:"size:64;index:idx_name;comment:display name"`
	Email   string `gorm:"size:128;uniqueIndex:idx_email"`
	Age     int    `gorm:"default:18"`
	Ignored string `gorm:"-:migration"`
}

func (mysqlMigrationUser) TableName() string { return "mysql_migration_users" }

type mysqlRenameIndexRow struct {
	ID   uint
	Name string `gorm:"size:64;index:idx_old,class:FULLTEXT,type:BTREE"`
}

func (mysqlRenameIndexRow) TableName() string { return "mysql_rename_index_rows" }

type mysqlFKParent struct {
	ID       uint
	Children []mysqlFKChild `gorm:"foreignKey:ParentID"`
}

func (mysqlFKParent) TableName() string { return "mysql_fk_parents" }

type mysqlFKChild struct {
	ID       uint
	ParentID uint
}

func (mysqlFKChild) TableName() string { return "mysql_fk_children" }

type mysqlCheckRow struct {
	ID     uint
	Status string `gorm:"size:16;check:status_nonempty,status <> ''"`
}

func (mysqlCheckRow) TableName() string { return "mysql_check_rows" }

func openMySQLMigrationDB(t *testing.T) (*gorm.DB, *mysqlMigrator, *fakePool) {
	t.Helper()
	pool := newFakePool(t)
	pool.server.reply("SELECT OB_VERSION()", testOBCEVersion)
	d := &Dialector{Config: &Config{Conn: pool, Mode: ob.CompatibilityModeMySQL}}
	db, err := gorm.Open(d, &gorm.Config{DisableAutomaticPing: true})
	if err != nil {
		t.Fatalf("gorm.Open: %v", err)
	}
	m, ok := db.Migrator().(*mysqlMigrator)
	if !ok {
		t.Fatalf("migrator type = %T", db.Migrator())
	}
	return db, m, pool
}

func parseTestStatement(t *testing.T, db *gorm.DB, model interface{}) *gorm.Statement {
	t.Helper()
	stmt := &gorm.Statement{DB: db}
	if err := stmt.Parse(model); err != nil {
		t.Fatalf("Parse(%T): %v", model, err)
	}
	return stmt
}

func TestMySQLAddColumn(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)

	if err := m.AddColumn("mysql_migration_users", "name"); err == nil {
		t.Fatal("AddColumn with a string value must fail without a schema")
	}
	if err := m.AddColumn(&mysqlMigrationUser{}, "Unknown"); err == nil {
		t.Fatal("AddColumn with an unknown field must fail")
	}
	if err := m.AddColumn(&mysqlMigrationUser{}, "Ignored"); err != nil {
		t.Fatalf("AddColumn ignored field: %v", err)
	}
	if execs := pool.server.recordedExecs(); len(execs) != 0 {
		t.Fatalf("ignored field executed DDL: %v", execs)
	}

	if err := m.AddColumn(&mysqlMigrationUser{}, "Name"); err != nil {
		t.Fatalf("AddColumn Name: %v", err)
	}
	if err := m.AddColumn(&mysqlMigrationUser{}, "ID"); err != nil {
		t.Fatalf("AddColumn ID: %v", err)
	}
	if err := m.AddColumn(&mysqlMigrationUser{}, "Age"); err != nil {
		t.Fatalf("AddColumn Age: %v", err)
	}
	execs := pool.server.recordedExecs()
	if len(execs) != 3 {
		t.Fatalf("AddColumn execs = %v", execs)
	}
	for _, want := range []string{
		"ALTER TABLE `mysql_migration_users` ADD `name` varchar(64)",
		"COMMENT 'display name'",
		"ALTER TABLE `mysql_migration_users` ADD `id` bigint unsigned AUTO_INCREMENT",
		"ADD PRIMARY KEY (`id`)",
		"DEFAULT 18",
	} {
		if !containsExec(execs, want) {
			t.Errorf("missing %q in execs %v", want, execs)
		}
	}

	errRejected := errors.New("add column rejected")
	pool.server.replyExecError(execs[0], errRejected)
	if err := m.AddColumn(&mysqlMigrationUser{}, "Name"); !errors.Is(err, errRejected) {
		t.Fatalf("AddColumn error = %v, want %v", err, errRejected)
	}
}

func TestMySQLAlterColumn(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)

	if err := m.AlterColumn("mysql_migration_users", "name"); err == nil {
		t.Fatal("AlterColumn with a string value must fail without a schema")
	}
	if err := m.AlterColumn(&mysqlMigrationUser{}, "Unknown"); err == nil {
		t.Fatal("AlterColumn with an unknown field must fail")
	}
	if err := m.AlterColumn(&mysqlMigrationUser{}, "Name"); err != nil {
		t.Fatalf("AlterColumn Name: %v", err)
	}
	m.dialector.DontSupportRenameColumnUnique = true
	if err := m.AlterColumn(&mysqlMigrationUser{}, "Email"); err != nil {
		t.Fatalf("AlterColumn Email: %v", err)
	}
	execs := pool.server.recordedExecs()
	if len(execs) != 2 {
		t.Fatalf("AlterColumn execs = %v", execs)
	}
	if !strings.Contains(execs[0], "ALTER TABLE `mysql_migration_users` MODIFY COLUMN `name` varchar(64)") {
		t.Fatalf("AlterColumn Name SQL = %q", execs[0])
	}
	if !strings.Contains(execs[1], "ALTER TABLE `mysql_migration_users` MODIFY COLUMN `email` varchar(128)") {
		t.Fatalf("AlterColumn Email SQL = %q", execs[1])
	}

	errRejected := errors.New("alter column rejected")
	pool.server.replyExecError(execs[0], errRejected)
	if err := m.AlterColumn(&mysqlMigrationUser{}, "Name"); !errors.Is(err, errRejected) {
		t.Fatalf("AlterColumn error = %v, want %v", err, errRejected)
	}
}

func TestMySQLRenameColumn(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)

	if !m.dialector.DontSupportRenameColumn {
		t.Fatal("the MySQL 5.7 profile must enable the RENAME COLUMN fallback")
	}
	if err := m.RenameColumn("mysql_migration_users", "name", "title"); err == nil {
		t.Fatal("RenameColumn without a schema and known fields must fail")
	}
	if err := m.RenameColumn(&mysqlMigrationUser{}, "Unknown", "Missing"); err == nil {
		t.Fatal("RenameColumn without known fields must fail")
	}
	if err := m.RenameColumn(&mysqlMigrationUser{}, "Name", "Title"); err != nil {
		t.Fatalf("RenameColumn old known: %v", err)
	}
	if err := m.RenameColumn(&mysqlMigrationUser{}, "Nickname", "Age"); err != nil {
		t.Fatalf("RenameColumn new known: %v", err)
	}
	if err := m.RenameColumn(&mysqlMigrationUser{}, "Name", "Age"); err != nil {
		t.Fatalf("RenameColumn both known: %v", err)
	}
	m.dialector.DontSupportRenameColumn = false
	if err := m.RenameColumn(&mysqlMigrationUser{}, "Name", "Age"); err != nil {
		t.Fatalf("RenameColumn native syntax: %v", err)
	}

	execs := pool.server.recordedExecs()
	if len(execs) != 4 {
		t.Fatalf("RenameColumn execs = %v", execs)
	}
	for _, want := range []string{
		"ALTER TABLE `mysql_migration_users` CHANGE `name` `Title` varchar(64)",
		"ALTER TABLE `mysql_migration_users` CHANGE `Nickname` `age` bigint",
		"ALTER TABLE `mysql_migration_users` CHANGE `name` `age` bigint",
		"ALTER TABLE `mysql_migration_users` RENAME COLUMN `name` TO `age`",
	} {
		if !containsExec(execs, want) {
			t.Errorf("missing %q in execs %v", want, execs)
		}
	}

	errRejected := errors.New("rename column rejected")
	m.dialector.DontSupportRenameColumn = true
	pool.server.replyExecError(execs[0], errRejected)
	if err := m.RenameColumn(&mysqlMigrationUser{}, "Name", "Title"); !errors.Is(err, errRejected) {
		t.Fatalf("RenameColumn error = %v, want %v", err, errRejected)
	}
}

func TestMySQLRenameColumnNativeError(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)
	m.dialector.DontSupportRenameColumn = false
	errRejected := errors.New("native rename rejected")
	pool.server.replyExecError("ALTER TABLE `mysql_migration_users` RENAME COLUMN `name` TO `age`", errRejected)
	if err := m.RenameColumn(&mysqlMigrationUser{}, "Name", "Age"); !errors.Is(err, errRejected) {
		t.Fatalf("RenameColumn native error = %v, want %v", err, errRejected)
	}
}

func firstRelationConstraintName(t *testing.T, db *gorm.DB, model interface{}) string {
	t.Helper()
	stmt := parseTestStatement(t, db, model)
	for _, rel := range stmt.Schema.Relationships.Relations {
		if constraint := rel.ParseConstraint(); constraint != nil {
			return constraint.Name
		}
	}
	t.Fatalf("no relationship constraint on %T", model)
	return ""
}

func TestMySQLDropConstraint(t *testing.T) {
	db, m, pool := openMySQLMigrationDB(t)

	m.dialector.DontSupportDropConstraint = false
	if err := m.DropConstraint(&mysqlMigrationUser{}, "named_constraint"); err != nil {
		t.Fatalf("DropConstraint standard syntax: %v", err)
	}
	execs := pool.server.recordedExecs()
	if len(execs) != 1 || execs[0] != "ALTER TABLE `mysql_migration_users` DROP CONSTRAINT `named_constraint`" {
		t.Fatalf("standard DropConstraint execs = %v", execs)
	}

	m.dialector.DontSupportDropConstraint = true
	relationName := firstRelationConstraintName(t, db, &mysqlFKParent{})
	if err := m.DropConstraint(&mysqlFKParent{}, relationName); err != nil {
		t.Fatalf("DropConstraint foreign key: %v", err)
	}
	if err := m.DropConstraint(&mysqlCheckRow{}, "status_nonempty"); err != nil {
		t.Fatalf("DropConstraint check: %v", err)
	}
	execs = pool.server.recordedExecs()
	if len(execs) != 3 {
		t.Fatalf("DropConstraint fallback execs = %v", execs)
	}
	if !strings.Contains(execs[1], "ALTER TABLE `mysql_fk_children` DROP FOREIGN KEY `"+relationName+"`") {
		t.Fatalf("foreign key SQL = %q", execs[1])
	}
	if execs[2] != "ALTER TABLE `mysql_check_rows` DROP CHECK `status_nonempty`" {
		t.Fatalf("check SQL = %q", execs[2])
	}

	replyMySQLCurrentDatabase(pool, "testdb", "testdb")
	pool.server.reply(mysqlHasIndexSQL, "1")
	if err := m.DropConstraint(&mysqlMigrationUser{}, "idx_name"); err != nil {
		t.Fatalf("DropConstraint index: %v", err)
	}
	execs = pool.server.recordedExecs()
	if len(execs) != 4 || execs[3] != "ALTER TABLE `mysql_migration_users` DROP INDEX `idx_name`" {
		t.Fatalf("index DropConstraint execs = %v", execs)
	}

	pool.server.reply(mysqlHasIndexSQL, "0")
	if err := m.DropConstraint(&mysqlMigrationUser{}, "missing_index"); err != nil {
		t.Fatalf("DropConstraint missing index: %v", err)
	}
	if got := pool.server.recordedExecs(); len(got) != 4 {
		t.Fatalf("missing index must not execute DDL: %v", got)
	}

	errRejected := errors.New("drop constraint rejected")
	pool.server.replyExecError(execs[2], errRejected)
	if err := m.DropConstraint(&mysqlCheckRow{}, "status_nonempty"); !errors.Is(err, errRejected) {
		t.Fatalf("DropConstraint error = %v, want %v", err, errRejected)
	}
}

func TestMySQLRenameIndex(t *testing.T) {
	db, m, pool := openMySQLMigrationDB(t)
	_ = db

	if err := m.RenameIndex(&mysqlMigrationUser{}, "idx_name", "idx_renamed"); err != nil {
		t.Fatalf("RenameIndex native: %v", err)
	}
	execs := pool.server.recordedExecs()
	if len(execs) != 1 || execs[0] != "ALTER TABLE `mysql_migration_users` RENAME INDEX `idx_name` TO `idx_renamed`" {
		t.Fatalf("native RenameIndex execs = %v", execs)
	}

	m.dialector.DontSupportRenameIndex = true
	if err := m.RenameIndex(&mysqlRenameIndexRow{}, "idx_old", "idx_new"); err != nil {
		t.Fatalf("RenameIndex rebuild: %v", err)
	}
	execs = pool.server.recordedExecs()
	if len(execs) != 3 {
		t.Fatalf("rebuild RenameIndex execs = %v", execs)
	}
	if execs[1] != "DROP INDEX `idx_old` ON `mysql_rename_index_rows`" {
		t.Fatalf("drop old index SQL = %q", execs[1])
	}
	if execs[2] != "CREATE FULLTEXT INDEX `idx_new` ON `mysql_rename_index_rows`(`name`) USING BTREE" {
		t.Fatalf("create replacement index SQL = %q", execs[2])
	}

	if err := m.RenameIndex(&mysqlMigrationUser{}, "idx_name", "idx_email"); err != nil {
		t.Fatalf("RenameIndex existing target: %v", err)
	}
	execs = pool.server.recordedExecs()
	if len(execs) != 5 || !strings.HasPrefix(execs[4], "CREATE UNIQUE INDEX `idx_email` ON `mysql_migration_users`") {
		t.Fatalf("existing target RenameIndex execs = %v", execs)
	}

	execsBefore := len(pool.server.recordedExecs())
	if err := m.RenameIndex(&mysqlRenameIndexRow{}, "missing_old", "missing_new"); err == nil {
		t.Fatal("RenameIndex without a schema index definition must fail")
	}
	if got := pool.server.recordedExecs(); len(got) != execsBefore+1 || !strings.Contains(got[len(got)-1], "DROP INDEX `missing_old`") {
		t.Fatalf("missing target RenameIndex execs = %v", got)
	}

	errRejected := errors.New("drop old index rejected")
	pool.server.replyExecError("DROP INDEX `idx_old` ON `mysql_rename_index_rows`", errRejected)
	if err := m.RenameIndex(&mysqlRenameIndexRow{}, "idx_old", "idx_new"); !errors.Is(err, errRejected) {
		t.Fatalf("RenameIndex error = %v, want %v", err, errRejected)
	}
}
