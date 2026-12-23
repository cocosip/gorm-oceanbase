package oceanbase

import (
	"strings"
	"testing"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
	"gorm.io/gorm/schema"
)

type conflictTestUser struct {
	ID   uint
	Name string
	Age  int
}

type conflictTestNoPK struct {
	Name string
	Age  int
}

type conflictTestEmpty struct{}

func newClauseTestStatement(t *testing.T, db *gorm.DB, model interface{}) *gorm.Statement {
	t.Helper()
	stmt := &gorm.Statement{DB: db, Clauses: map[string]clause.Clause{}}
	if model != nil {
		if err := stmt.Parse(model); err != nil {
			t.Fatalf("Parse(%T): %v", model, err)
		}
	}
	return stmt
}

func TestBuildOnDuplicateKeyUpdateFallback(t *testing.T) {
	db := openWithFakeDB(t)

	t.Run("non conflict expression", func(t *testing.T) {
		stmt := newClauseTestStatement(t, db, nil)
		buildOnDuplicateKeyUpdate(clause.Clause{
			Name:       clauseOnConflict,
			Expression: clause.Expr{SQL: "DO NOTHING"},
		}, stmt)
		if got := stmt.SQL.String(); got != "ON CONFLICT DO NOTHING" {
			t.Fatalf("fallback SQL = %q", got)
		}
	})

	t.Run("empty conflict without schema", func(t *testing.T) {
		stmt := newClauseTestStatement(t, db, nil)
		buildOnDuplicateKeyUpdate(clause.Clause{Name: clauseOnConflict, Expression: clause.OnConflict{}}, stmt)
		if got := stmt.SQL.String(); got != "ON DUPLICATE KEY UPDATE " {
			t.Fatalf("empty SQL = %q", got)
		}
	})

	t.Run("empty conflict uses primary key", func(t *testing.T) {
		stmt := newClauseTestStatement(t, db, &conflictTestUser{})
		buildOnDuplicateKeyUpdate(clause.Clause{Name: clauseOnConflict, Expression: clause.OnConflict{}}, stmt)
		if got := stmt.SQL.String(); got != "ON DUPLICATE KEY UPDATE `id`=`id`" {
			t.Fatalf("primary key SQL = %q", got)
		}
	})

	t.Run("empty conflict falls back to first column", func(t *testing.T) {
		stmt := newClauseTestStatement(t, db, &conflictTestNoPK{})
		buildOnDuplicateKeyUpdate(clause.Clause{Name: clauseOnConflict, Expression: clause.OnConflict{}}, stmt)
		if got := stmt.SQL.String(); got != "ON DUPLICATE KEY UPDATE `name`=`name`" {
			t.Fatalf("first column SQL = %q", got)
		}
	})

	t.Run("empty conflict without columns", func(t *testing.T) {
		stmt := newClauseTestStatement(t, db, &conflictTestEmpty{})
		buildOnDuplicateKeyUpdate(clause.Clause{Name: clauseOnConflict, Expression: clause.OnConflict{}}, stmt)
		if got := stmt.SQL.String(); got != "ON DUPLICATE KEY UPDATE " {
			t.Fatalf("columnless SQL = %q", got)
		}
	})

	t.Run("multiple assignments", func(t *testing.T) {
		stmt := newClauseTestStatement(t, db, &conflictTestUser{})
		buildOnDuplicateKeyUpdate(clause.Clause{
			Name: clauseOnConflict,
			Expression: clause.OnConflict{DoUpdates: []clause.Assignment{
				{Column: clause.Column{Name: "name"}, Value: clause.Column{Name: "name"}},
				{Column: clause.Column{Name: "age"}, Value: clause.Column{Table: excludedTable, Name: "age"}},
			}},
		}, stmt)
		got := stmt.SQL.String()
		if !strings.Contains(got, "`name`=`name`") || !strings.Contains(got, "`age`=VALUES(`age`)") || !strings.Contains(got, ",") {
			t.Fatalf("assignments SQL = %q", got)
		}
	})
}

func TestMySQLTimeAndCustomTypeDefaults(t *testing.T) {
	precision := 5
	d := &Dialector{Config: &Config{DefaultDatetimePrecision: &precision}}
	if got := d.mysqlTimeType(&schema.Field{DataType: schema.Time, NotNull: true}); got != "datetime(5)" {
		t.Fatalf("configured default precision = %q", got)
	}
	d.DisableDatetimePrecision = true
	if got := d.mysqlTimeType(&schema.Field{DataType: schema.Time}); got != "datetime NULL" {
		t.Fatalf("disabled precision = %q", got)
	}

	custom := d.mysqlCustomType(&schema.Field{DataType: schema.DataType("varchar(10) AUTO_INCREMENT"), AutoIncrement: true})
	if custom != "varchar(10) AUTO_INCREMENT" {
		t.Fatalf("existing AUTO_INCREMENT was duplicated: %q", custom)
	}
	if got := d.mysqlCustomType(&schema.Field{DataType: schema.DataType("custom_type"), AutoIncrement: true}); got != "custom_type AUTO_INCREMENT" {
		t.Fatalf("custom auto increment type = %q", got)
	}
}
