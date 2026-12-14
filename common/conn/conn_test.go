package conn

import (
	"testing"

	"github.com/mangenotwork/extras/common/conf"
)

func TestNewMysqlDriverValidation(t *testing.T) {
	if _, err := NewMysqlDriver("db", "u", "p", ""); err == nil {
		t.Fatalf("NewMysqlDriver with empty host expected error, got nil")
	}

	m, err := NewMysqlDriver("db1", "u1", "p1", "127.0.0.1:3306")
	if err != nil {
		t.Fatalf("NewMysqlDriver err = %v", err)
	}
	if m == nil {
		t.Fatalf("NewMysqlDriver returned nil")
	}
	if m.dataBase != "db1" || m.user != "u1" || m.password != "p1" || m.host != "127.0.0.1:3306" {
		t.Fatalf("MysqlDriver fields = %+v", m)
	}
	if !m.log {
		t.Fatalf("new MysqlDriver should enable log")
	}
	if m.maxOpenConn != 10 || m.maxIdleConn != 10 {
		t.Fatalf("default conns = (%d, %d), want (10, 10)", m.maxOpenConn, m.maxIdleConn)
	}
}

// sql.Open 是懒连接, 不会真实拨号, 因此离线环境也能通过
func TestMysqlDriverConn(t *testing.T) {
	m, err := NewMysqlDriver("db1", "u1", "p1", "127.0.0.1:1")
	if err != nil {
		t.Fatalf("NewMysqlDriver err = %v", err)
	}
	m.CloseLog()
	if m.log {
		t.Fatalf("CloseLog did not disable log")
	}
	if err := m.Conn(); err != nil {
		t.Fatalf("Conn err = %v", err)
	}
	if m.DB == nil {
		t.Fatalf("Conn did not open DB")
	}

	// maxOpenConn/maxIdleConn 为 0 时 Conn 会填充默认值
	m.SetMaxOpenConn(0)
	m.SetMaxIdleConn(0)
	if err := m.Conn(); err != nil {
		t.Fatalf("second Conn err = %v", err)
	}
	if m.maxOpenConn != 10 || m.maxIdleConn != 5 {
		t.Fatalf("Conn defaults = (%d, %d), want (10, 5)", m.maxOpenConn, m.maxIdleConn)
	}

	// 显式设置后使用设置值
	m.SetMaxOpenConn(20)
	m.SetMaxIdleConn(15)
	if err := m.Conn(); err != nil {
		t.Fatalf("third Conn err = %v", err)
	}
	if m.maxOpenConn != 20 || m.maxIdleConn != 15 {
		t.Fatalf("Conn values = (%d, %d), want (20, 15)", m.maxOpenConn, m.maxIdleConn)
	}
	m.DB.Close()
}

func TestInitMysqlDriver(t *testing.T) {
	oldMysql := conf.Arg.Mysql
	oldDBs := mysqlDriverDBs
	t.Cleanup(func() {
		conf.Arg.Mysql = oldMysql
		mysqlDriverDBs = oldDBs
	})

	// 空配置: 创建空 map, 不 panic
	conf.Arg.Mysql = nil
	InitMysqlDriver()
	if mysqlDriverDBs == nil || len(mysqlDriverDBs) != 0 {
		t.Fatalf("InitMysqlDriver(nil) map = %v", mysqlDriverDBs)
	}

	// 正常配置
	conf.Arg.Mysql = []*conf.Mysql{
		{DBName: "db-x", User: "u", Password: "p", Host: "127.0.0.1:1"},
	}
	InitMysqlDriver()
	if len(mysqlDriverDBs) != 1 {
		t.Fatalf("InitMysqlDriver map len = %d, want 1", len(mysqlDriverDBs))
	}
	if _, ok := mysqlDriverDBs["db-x"]; !ok {
		t.Fatalf("InitMysqlDriver missing db-x: %v", mysqlDriverDBs)
	}

	// GetMysqlDriver 会调用 Conn(懒连接)
	m := GetMysqlDriver("db-x")
	if m == nil {
		t.Fatalf("GetMysqlDriver returned nil")
	}
	if m.DB == nil {
		t.Fatalf("GetMysqlDriver did not init DB")
	}
	m.DB.Close()
}

// mysqlDriverDBs 为空时 GetMysqlDriver 通过 logger.Panic 触发 panic
func TestGetMysqlDriverNotInitPanics(t *testing.T) {
	oldDBs := mysqlDriverDBs
	t.Cleanup(func() { mysqlDriverDBs = oldDBs })
	mysqlDriverDBs = nil

	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("GetMysqlDriver on empty map expected panic, got none")
		}
	}()
	GetMysqlDriver("no-such-db")
}

// 未配置 Mongo 时 MongoConn 会 panic
func TestMongoConnNilConfPanics(t *testing.T) {
	old := conf.Arg.Mongo
	t.Cleanup(func() { conf.Arg.Mongo = old })
	conf.Arg.Mongo = nil

	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatalf("MongoConn with nil conf expected panic, got none")
			}
		}()
		MongoConn()
	}()

	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatalf("GetMongoDB with nil conf expected panic, got none")
			}
		}()
		GetMongoDB("db")
	}()

	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatalf("GetMongoCollection with nil conf expected panic, got none")
			}
		}()
		GetMongoCollection("db", "c")
	}()
}

// 未配置 Redis 时 RedisConn 会 panic (newRedisClient 解引用 nil 配置)
func TestRedisConnNilConfPanics(t *testing.T) {
	old := conf.Arg.Redis
	t.Cleanup(func() { conf.Arg.Redis = old })
	conf.Arg.Redis = nil

	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("RedisConn with nil conf expected panic, got none")
		}
	}()
	RedisConn()
}

// 不可达地址: redis.Dial 立即失败, setDialog 返回错误
func TestSetDialogDialError(t *testing.T) {
	rc := &conf.Redis{Host: "127.0.0.1", Port: "1"}
	c, err := setDialog(rc)
	if err == nil {
		if c != nil {
			c.Close()
		}
		t.Fatalf("setDialog(unreachable) expected error, got nil")
	}
	if c != nil {
		t.Fatalf("setDialog(unreachable) conn = %v, want nil", c)
	}
}

func TestInitMysqlGormEmptyConfig(t *testing.T) {
	oldMysql := conf.Arg.Mysql
	oldGorm := mysqlGorm
	t.Cleanup(func() {
		conf.Arg.Mysql = oldMysql
		mysqlGorm = oldGorm
	})

	conf.Arg.Mysql = nil
	InitMysqlGorm()
	if mysqlGorm == nil || len(mysqlGorm) != 0 {
		t.Fatalf("InitMysqlGorm(nil) map = %v", mysqlGorm)
	}

	// 未 init 时 GetGorm 通过 logger.Panic 触发 panic
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatalf("GetGorm on empty map expected panic, got none")
			}
		}()
		GetGorm("no-such-db")
	}()
}

// InitMysqlGorm 遇到缺少字段的配置会 panic (newORM 内检查)
func TestInitMysqlGormBadConfigPanics(t *testing.T) {
	oldMysql := conf.Arg.Mysql
	oldGorm := mysqlGorm
	t.Cleanup(func() {
		conf.Arg.Mysql = oldMysql
		mysqlGorm = oldGorm
	})

	conf.Arg.Mysql = []*conf.Mysql{{DBName: "d", User: "", Password: "p", Host: "h"}}
	func() {
		defer func() {
			if r := recover(); r == nil {
				t.Fatalf("InitMysqlGorm with empty user expected panic, got none")
			}
		}()
		InitMysqlGorm()
	}()
}

// newORM 参数不完整时直接 panic, 不会尝试连接数据库
func TestNewORMValidationPanics(t *testing.T) {
	for _, c := range []struct{ db, user, pwd, host string }{
		{"", "u", "p", "h"},
		{"d", "", "p", "h"},
		{"d", "u", "", "h"},
		{"d", "u", "p", ""},
	} {
		func() {
			defer func() {
				if r := recover(); r == nil {
					t.Fatalf("newORM(%q,%q,%q,%q) expected panic, got none", c.db, c.user, c.pwd, c.host)
				}
			}()
			_, _ = newORM(c.db, c.user, c.pwd, c.host, false)
		}()
	}
}
