package dao

// The IM-Msg DAO only talks to MySQL (conn.GetMysqlDriver / gorm), which is
// unreachable in this environment: InitUserBaseTable would panic inside
// conn.GetMysqlDriver because the driver was never initialised. Only the pure
// DDL template is asserted here; the DB paths are reported as skipped.

import (
	"fmt"
	"strings"
	"testing"

	"github.com/mangenotwork/extras/apps/IM-Msg/global"
)

func TestUserBaseTableDDLTemplate(t *testing.T) {
	for i := 0; i < global.MaxMsgTable; i++ {
		ddl := fmt.Sprintf(userBaseTable, i)
		want := fmt.Sprintf("CREATE TABLE %s (", fmt.Sprintf(global.MsgTableName, i))
		if !strings.HasPrefix(ddl, want) {
			t.Fatalf("table %d: ddl does not start with %q: %q", i, want, ddl)
		}
		for _, col := range []string{"send_type", "from_uid", "to_uid", "content", "send_time", "PRIMARY KEY (id)"} {
			if !strings.Contains(ddl, col) {
				t.Fatalf("table %d: ddl missing column %q", i, col)
			}
		}
		if !strings.Contains(ddl, "ENGINE=InnoDB") {
			t.Fatalf("table %d: unexpected engine clause", i)
		}
	}
}

func TestTableNameTemplateHasSingleVerb(t *testing.T) {
	if strings.Count(global.MsgTableName, "%d") != 1 {
		t.Fatalf("MsgTableName must contain exactly one %%d: %q", global.MsgTableName)
	}
	// A table name produced from the template must not contain a formatting verb.
	if name := fmt.Sprintf(global.MsgTableName, 3); name != "msg_3" {
		t.Fatalf("table name for 3: want msg_3 got %q", name)
	}
}
