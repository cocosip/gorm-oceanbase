package oceanbase

import (
	"database/sql/driver"
	"errors"
	"reflect"
	"strings"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/migrator"
)

const (
	mysqlCurrentDatabaseSQL = "SELECT DATABASE()"
	mysqlSchemaLookupSQL    = "SELECT SCHEMA_NAME from Information_schema.SCHEMATA where SCHEMA_NAME LIKE ? ORDER BY SCHEMA_NAME=? DESC,SCHEMA_NAME limit 1"
	mysqlHasTableSQL        = "SELECT count(*) FROM information_schema.tables WHERE table_schema = ? AND table_name = ? AND table_type = ?"
	mysqlHasColumnSQL       = "SELECT count(*) FROM INFORMATION_SCHEMA.columns WHERE table_schema = ? AND table_name = ? AND column_name = ?"
	mysqlHasConstraintSQL   = "SELECT count(*) FROM INFORMATION_SCHEMA.table_constraints WHERE constraint_schema = ? AND table_name = ? AND constraint_name = ?"
	mysqlHasIndexSQL        = "SELECT count(*) FROM information_schema.statistics WHERE table_schema = ? AND table_name = ? AND index_name = ?"
	mysqlTablesSQL          = "SELECT TABLE_NAME FROM information_schema.tables where TABLE_SCHEMA=?"
	mysqlTableTypeSQL       = "SELECT table_schema, table_name, table_type, table_comment FROM information_schema.tables WHERE table_schema = ? AND table_name = ?"
	mysqlIndexColumns       = "TABLE_NAME,COLUMN_NAME,INDEX_NAME,NON_UNIQUE"
)

func replyMySQLCurrentDatabase(pool *fakePool, baseName, resolvedName string) {
	pool.server.reply(mysqlCurrentDatabaseSQL, baseName)
	pool.server.reply(mysqlSchemaLookupSQL, resolvedName)
}

func TestMySQLCurrentDatabaseAndGetTables(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)
	replyMySQLCurrentDatabase(pool, "base_db", "base_db_extended")

	if got := m.CurrentDatabase(); got != "base_db_extended" {
		t.Fatalf("CurrentDatabase = %q, want longest matching schema", got)
	}
	pool.server.replyRows(mysqlTablesSQL, []string{"TABLE_NAME"}, [][]driver.Value{
		{"users"},
		{"orders"},
	})
	tables, err := m.GetTables()
	if err != nil {
		t.Fatalf("GetTables: %v", err)
	}
	if want := []string{"users", "orders"}; !reflect.DeepEqual(tables, want) {
		t.Fatalf("GetTables = %v, want %v", tables, want)
	}
	if !containsQuery(pool.server.recordedQueries(), mysqlCurrentDatabaseSQL) {
		t.Fatalf("CurrentDatabase query not recorded: %v", pool.server.recordedQueries())
	}
}

func TestMySQLCurrentSchema(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)

	schemaName, table := m.CurrentSchema(nil, "other.users")
	if schemaName != "other" || table != "users" {
		t.Fatalf("qualified CurrentSchema = %q.%q", schemaName, table)
	}
	if queries := pool.server.recordedQueries(); len(queries) != 1 || queries[0] != "SELECT OB_VERSION()" {
		t.Fatalf("qualified CurrentSchema must not query: %v", queries)
	}

	replyMySQLCurrentDatabase(pool, "base_db", "base_db_extended")
	schemaName, table = m.CurrentSchema(nil, "mysql_migration_users")
	if schemaName != "base_db_extended" || table != "mysql_migration_users" {
		t.Fatalf("unqualified CurrentSchema = %q.%q", schemaName, table)
	}
}

func TestMySQLGetIndexes(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)
	replyMySQLCurrentDatabase(pool, "testdb", "testdb")
	pool.server.replyRows(mysqlIndexSQL, strings.Split(mysqlIndexColumns, ","), [][]driver.Value{
		{"migrate_users", "id", "PRIMARY", int64(0)},
		{"migrate_users", "email", "idx_email", int64(0)},
		{"migrate_users", "name", "idx_name", int64(1)},
		{"migrate_users", "age", "idx_name", int64(1)},
	})

	indexes, err := m.GetIndexes(&migrateUser{})
	if err != nil {
		t.Fatalf("GetIndexes: %v", err)
	}
	if len(indexes) != 3 {
		t.Fatalf("GetIndexes returned %d indexes: %+v", len(indexes), indexes)
	}
	byName := map[string]gorm.Index{}
	for _, idx := range indexes {
		byName[idx.Name()] = idx
	}
	primary := byName["PRIMARY"]
	if primary == nil {
		t.Fatal("missing PRIMARY index")
	}
	if pk, ok := primary.PrimaryKey(); !ok || !pk {
		t.Fatalf("PRIMARY PrimaryKey = %v, %v", pk, ok)
	}
	email := byName["idx_email"]
	if email == nil || email.Table() != "migrate_users" {
		t.Fatalf("idx_email = %+v", email)
	}
	if unique, ok := email.Unique(); !ok || !unique {
		t.Fatalf("idx_email Unique = %v, %v", unique, ok)
	}
	if cols := email.Columns(); !reflect.DeepEqual(cols, []string{"email"}) {
		t.Fatalf("idx_email columns = %v", cols)
	}
	nameIdx := byName["idx_name"]
	if nameIdx == nil {
		t.Fatal("missing idx_name")
	}
	if unique, ok := nameIdx.Unique(); !ok || unique {
		t.Fatalf("idx_name Unique = %v, %v", unique, ok)
	}
	if cols := nameIdx.Columns(); !reflect.DeepEqual(cols, []string{"name", "age"}) {
		t.Fatalf("idx_name columns = %v", cols)
	}

	pool.server.replyRows(mysqlIndexSQL, strings.Split(mysqlIndexColumns, ","), nil)
	empty, err := m.GetIndexes(&migrateUser{})
	if err != nil || len(empty) != 0 {
		t.Fatalf("empty GetIndexes = %v, %v", empty, err)
	}

	errIndexes := errors.New("statistics unavailable")
	pool.server.replyError(mysqlIndexSQL, errIndexes)
	if _, err := m.GetIndexes(&migrateUser{}); !errors.Is(err, errIndexes) {
		t.Fatalf("GetIndexes error = %v, want %v", err, errIndexes)
	}

	grouped, names := groupByMySQLIndexName(nil)
	if len(grouped) != 0 || len(names) != 0 {
		t.Fatalf("groupByMySQLIndexName(nil) = %v, %v", grouped, names)
	}
}

func TestMySQLTableType(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)
	replyMySQLCurrentDatabase(pool, "testdb", "testdb")
	pool.server.replyRows(mysqlTableTypeSQL, []string{"table_schema", "table_name", "table_type", "table_comment"}, [][]driver.Value{
		{"testdb", "migrate_users", "BASE TABLE", "users table"},
	})
	tableType, err := m.TableType(&migrateUser{})
	if err != nil {
		t.Fatalf("TableType: %v", err)
	}
	if tableType.Schema() != "testdb" || tableType.Name() != "migrate_users" || tableType.Type() != "BASE TABLE" {
		t.Fatalf("TableType = schema %q name %q type %q", tableType.Schema(), tableType.Name(), tableType.Type())
	}
	if comment, ok := tableType.Comment(); !ok || comment != "users table" {
		t.Fatalf("TableType comment = %q, %v", comment, ok)
	}

	errTableType := errors.New("table metadata unavailable")
	pool.server.replyError(mysqlTableTypeSQL, errTableType)
	if _, err := m.TableType(&migrateUser{}); !errors.Is(err, errTableType) {
		t.Fatalf("TableType error = %v, want %v", err, errTableType)
	}
}

func TestMySQLHasTableAndHasColumn(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)
	replyMySQLCurrentDatabase(pool, "testdb", "testdb")

	pool.server.reply(mysqlHasTableSQL, "1")
	if !m.HasTable(&migrateUser{}) {
		t.Fatal("HasTable = false with count 1")
	}
	pool.server.reply(mysqlHasTableSQL, "0")
	if m.HasTable(&migrateUser{}) {
		t.Fatal("HasTable = true with count 0")
	}
	pool.server.replyError(mysqlHasTableSQL, errors.New("has table unavailable"))
	if m.HasTable(&migrateUser{}) {
		t.Fatal("HasTable must fail closed on a query error")
	}

	pool.server.reply(mysqlHasColumnSQL, "1")
	if !m.HasColumn(&mysqlMigrationUser{}, "Name") {
		t.Fatal("HasColumn(Name) = false with count 1")
	}
	pool.server.reply(mysqlHasColumnSQL, "0")
	if m.HasColumn(&mysqlMigrationUser{}, "Missing") {
		t.Fatal("HasColumn(Missing) = true with count 0")
	}
	pool.server.reply(mysqlHasColumnSQL, "1")
	if !m.HasColumn("some_table", "raw_column") {
		t.Fatal("HasColumn on a raw table name must not require a schema")
	}
	pool.server.replyError(mysqlHasColumnSQL, errors.New("has column unavailable"))
	if m.HasColumn(&mysqlMigrationUser{}, "Name") {
		t.Fatal("HasColumn must fail closed on a query error")
	}
}

const mysqlColumnTypesBaseSQL = "SELECT column_name, column_default, is_nullable = 'YES', data_type, character_maximum_length, column_type, column_key, extra, column_comment, numeric_precision, numeric_scale "

func mysqlColumnTypesSQL(disableDatetimePrecision bool) string {
	query := mysqlColumnTypesBaseSQL
	if !disableDatetimePrecision {
		query += ", datetime_precision "
	}
	return query + "FROM information_schema.columns WHERE table_schema = ? AND table_name = ? ORDER BY ORDINAL_POSITION"
}

const (
	mysqlColumnTypesFirstQuery = "SELECT * FROM `mysql_migration_users` LIMIT ?"
)

var mysqlColumnTypesFirstColumns = []string{"id", "email", "name", "legacy", "note"}

func TestMySQLColumnTypes(t *testing.T) {
	t.Run("datetime precision and flags", testMySQLColumnTypesWithPrecision)
	t.Run("disabled datetime precision", testMySQLColumnTypesDisabledPrecision)
}

func testMySQLColumnTypesWithPrecision(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)
	replyMySQLCurrentDatabase(pool, "testdb", "testdb")
	m.dialector.DontSupportNullAsDefaultValue = true
	pool.server.replyRows(mysqlColumnTypesFirstQuery, mysqlColumnTypesFirstColumns, nil)
	columns := []string{
		"column_name", "column_default", "is_nullable", "data_type", "character_maximum_length",
		"column_type", "column_key", "extra", "column_comment", "numeric_precision", "numeric_scale",
		"datetime_precision",
	}
	pool.server.replyRows(mysqlColumnTypesSQL(false), columns, [][]driver.Value{
		{"id", nil, int64(1), "bigint", nil, "bigint", "PRI", "auto_increment", "primary id", int64(20), int64(0), int64(6)},
		{"email", "'a@b.c'", int64(0), "varchar", int64(128), "varchar(128)", "UNI", "", "user email", nil, nil, nil},
		{"name", "''", int64(1), "varchar", int64(64), "varchar(64)", "", "", "", nil, nil, nil},
		{"legacy", "NULL", int64(1), "int", nil, "int", "", "", "", nil, nil, nil},
		{"note", "'abc\\'", int64(1), "varchar", int64(32), "varchar(32)", "", "", "", nil, nil, nil},
		{"other", nil, int64(1), "text", nil, "text", "", "", "", nil, nil, nil},
	})

	columnTypes, err := m.ColumnTypes(&mysqlMigrationUser{})
	if err != nil {
		t.Fatalf("ColumnTypes: %v", err)
	}
	if len(columnTypes) != 6 {
		t.Fatalf("ColumnTypes returned %d columns", len(columnTypes))
	}
	assertMySQLIDColumn(t, columnTypes[0])
	assertMySQLEmailColumn(t, columnTypes[1])

	if value, ok := columnTypes[2].DefaultValue(); !ok || value != "" {
		t.Fatalf("name DefaultValue = %q, %v, want empty literal", value, ok)
	}
	if value, ok := columnTypes[3].DefaultValue(); ok || value != "" {
		t.Fatalf("legacy NULL DefaultValue = %q, %v, want absent", value, ok)
	}
	if value, ok := columnTypes[4].DefaultValue(); !ok || value != `'abc\'` {
		t.Fatalf("escaped DefaultValue = %q, %v", value, ok)
	}
	if columnTypes[5].(migrator.ColumnType).SQLColumnType != nil {
		t.Fatal("unmatched raw column must have no SQLColumnType")
	}
}

func assertMySQLIDColumn(t *testing.T, id gorm.ColumnType) {
	t.Helper()
	if id.Name() != "id" || id.DatabaseTypeName() != "bigint" {
		t.Fatalf("id type = %q, %q", id.Name(), id.DatabaseTypeName())
	}
	if pk, ok := id.PrimaryKey(); !ok || !pk {
		t.Fatalf("id PrimaryKey = %v, %v", pk, ok)
	}
	if auto, ok := id.AutoIncrement(); !ok || !auto {
		t.Fatalf("id AutoIncrement = %v, %v", auto, ok)
	}
	if nullable, ok := id.Nullable(); !ok || !nullable {
		t.Fatalf("id Nullable = %v, %v", nullable, ok)
	}
	if precision, scale, ok := id.DecimalSize(); !ok || precision != 6 || scale != 0 {
		t.Fatalf("id DecimalSize = %d, %d, %v", precision, scale, ok)
	}
	if comment, ok := id.Comment(); !ok || comment != "primary id" {
		t.Fatalf("id Comment = %q, %v", comment, ok)
	}
	if _, ok := id.DefaultValue(); ok {
		t.Fatal("id without a default must not report one")
	}
	if raw, ok := id.(migrator.ColumnType); !ok || raw.SQLColumnType == nil || raw.SQLColumnType.Name() != "id" {
		t.Fatalf("id SQLColumnType was not linked: %#v", id)
	}
}

func assertMySQLEmailColumn(t *testing.T, email gorm.ColumnType) {
	t.Helper()
	if unique, ok := email.Unique(); !ok || !unique {
		t.Fatalf("email Unique = %v, %v", unique, ok)
	}
	if value, ok := email.DefaultValue(); !ok || value != "a@b.c" {
		t.Fatalf("email DefaultValue = %q, %v", value, ok)
	}
	if length, ok := email.Length(); !ok || length != 128 {
		t.Fatalf("email Length = %d, %v", length, ok)
	}
	if ct, ok := email.ColumnType(); !ok || ct != "varchar(128)" {
		t.Fatalf("email ColumnType = %q, %v", ct, ok)
	}
	if _, _, ok := email.(migrator.ColumnType).SQLColumnType.DecimalSize(); ok {
		t.Fatal("fake driver does not report decimal size")
	}
}

func testMySQLColumnTypesDisabledPrecision(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)
	replyMySQLCurrentDatabase(pool, "testdb", "testdb")
	m.dialector.DisableDatetimePrecision = true
	pool.server.replyRows(mysqlColumnTypesFirstQuery, mysqlColumnTypesFirstColumns, nil)
	columns := []string{
		"column_name", "column_default", "is_nullable", "data_type", "character_maximum_length",
		"column_type", "column_key", "extra", "column_comment", "numeric_precision", "numeric_scale",
	}
	pool.server.replyRows(mysqlColumnTypesSQL(true), columns, [][]driver.Value{
		{"id", nil, int64(1), "bigint", nil, "bigint", "PRI", "auto_increment", "", nil, nil},
		{"legacy", "NULL", int64(1), "int", nil, "int", "", "", "", nil, nil},
	})
	columnTypes, err := m.ColumnTypes(&mysqlMigrationUser{})
	if err != nil {
		t.Fatalf("ColumnTypes disabled precision: %v", err)
	}
	if len(columnTypes) != 2 {
		t.Fatalf("ColumnTypes returned %d columns", len(columnTypes))
	}
	if _, _, ok := columnTypes[0].DecimalSize(); ok {
		t.Fatal("datetime precision must stay unset when disabled")
	}
	if value, ok := columnTypes[1].DefaultValue(); !ok || value != "NULL" {
		t.Fatalf("legacy DefaultValue = %q, %v, want literal NULL", value, ok)
	}
}

func TestMySQLColumnTypesErrors(t *testing.T) {
	t.Run("first query error", testMySQLColumnTypesFirstQueryError)
	t.Run("metadata query error", testMySQLColumnTypesMetadataQueryError)
	t.Run("metadata scan error", testMySQLColumnTypesMetadataScanError)
}

func testMySQLColumnTypesFirstQueryError(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)
	replyMySQLCurrentDatabase(pool, "testdb", "testdb")
	errFirst := errors.New("probe table unavailable")
	pool.server.replyError(mysqlColumnTypesFirstQuery, errFirst)
	got, err := m.ColumnTypes(&mysqlMigrationUser{})
	if !errors.Is(err, errFirst) || len(got) != 0 {
		t.Fatalf("ColumnTypes = %v, %v; want empty and %v", got, err, errFirst)
	}
}

func testMySQLColumnTypesMetadataQueryError(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)
	replyMySQLCurrentDatabase(pool, "testdb", "testdb")
	pool.server.replyRows(mysqlColumnTypesFirstQuery, mysqlColumnTypesFirstColumns, nil)
	errMeta := errors.New("metadata unavailable")
	pool.server.replyError(mysqlColumnTypesSQL(false), errMeta)
	got, err := m.ColumnTypes(&mysqlMigrationUser{})
	if !errors.Is(err, errMeta) || len(got) != 0 {
		t.Fatalf("ColumnTypes = %v, %v; want empty and %v", got, err, errMeta)
	}
}

func testMySQLColumnTypesMetadataScanError(t *testing.T) {
	_, m, pool := openMySQLMigrationDB(t)
	replyMySQLCurrentDatabase(pool, "testdb", "testdb")
	pool.server.replyRows(mysqlColumnTypesFirstQuery, mysqlColumnTypesFirstColumns, nil)
	columns := []string{
		"column_name", "column_default", "is_nullable", "data_type", "character_maximum_length",
		"column_type", "column_key", "extra", "column_comment", "numeric_precision", "numeric_scale",
		"datetime_precision",
	}
	pool.server.replyRows(mysqlColumnTypesSQL(false), columns, [][]driver.Value{
		{"id", nil, int64(1), "bigint", nil, "bigint", "PRI", "auto_increment", "", int64(20), "not-a-number", int64(0)},
	})
	if _, err := m.ColumnTypes(&mysqlMigrationUser{}); err == nil {
		t.Fatal("ColumnTypes must report metadata scan errors")
	}
}
