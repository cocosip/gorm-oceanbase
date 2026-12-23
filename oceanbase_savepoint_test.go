package oceanbase

import (
	"testing"
)

func TestDialectorNameAndSavepoints(t *testing.T) {
	db, dialector, pool := openOracleWithFakeDB(t)
	if got := dialector.Name(); got != DefaultDriverName {
		t.Fatalf("Name = %q, want %q", got, DefaultDriverName)
	}
	if tx := db.SavePoint("sp_one"); tx.Error != nil {
		t.Fatalf("SavePoint: %v", tx.Error)
	}
	if tx := db.RollbackTo("sp_one"); tx.Error != nil {
		t.Fatalf("RollbackTo: %v", tx.Error)
	}
	execs := pool.server.recordedExecs()
	if len(execs) != 2 || execs[0] != "SAVEPOINT sp_one" || execs[1] != "ROLLBACK TO SAVEPOINT sp_one" {
		t.Fatalf("savepoint execs = %v", execs)
	}
}
