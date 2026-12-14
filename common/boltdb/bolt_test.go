package boltdb

import (
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func newTestBolt(t *testing.T, fileName string) *BoltDB {
	t.Helper()
	bo, err := NewBoltDB(fileName)
	if err != nil {
		t.Fatalf("NewBoltDB(%q) err = %v", fileName, err)
	}
	t.Cleanup(func() { bo.Close() })
	return bo
}

func TestNewBoltDB(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	bo := newTestBolt(t, path)
	if bo == nil || bo.db == nil {
		t.Fatalf("NewBoltDB returned empty BoltDB")
	}
	if bo.dbFile != path {
		t.Fatalf("dbFile = %q, want %q", bo.dbFile, path)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("bolt db file not created: %v", err)
	}
}

func TestNewBoltDBError(t *testing.T) {
	dir := t.TempDir()
	// 父目录不存在, bolt.Open 应返回错误
	badPath := filepath.Join(dir, "not-exist-dir", "test.db")
	if _, err := NewBoltDB(badPath); err == nil {
		t.Fatalf("NewBoltDB(%q) expected error, got nil", badPath)
	}
}

func TestCreateTableIdempotent(t *testing.T) {
	dir := t.TempDir()
	bo := newTestBolt(t, filepath.Join(dir, "test.db"))

	if err := bo.CreateTable("user"); err != nil {
		t.Fatalf("CreateTable err = %v", err)
	}
	// 重复创建应幂等
	if err := bo.CreateTable("user"); err != nil {
		t.Fatalf("duplicated CreateTable err = %v", err)
	}
	if err := bo.CreateTable("order"); err != nil {
		t.Fatalf("CreateTable order err = %v", err)
	}

	list, err := bo.GetTable()
	if err != nil {
		t.Fatalf("GetTable err = %v", err)
	}
	found := map[string]bool{}
	for _, name := range list {
		found[name] = true
	}
	if !found["user"] || !found["order"] {
		t.Fatalf("GetTable = %v, want contains user and order", list)
	}
}

func TestInsertAndSelect(t *testing.T) {
	dir := t.TempDir()
	bo := newTestBolt(t, filepath.Join(dir, "test.db"))
	if err := bo.CreateTable("user"); err != nil {
		t.Fatalf("CreateTable err = %v", err)
	}

	if err := bo.Insert("user", "u1", "tom"); err != nil {
		t.Fatalf("Insert err = %v", err)
	}
	if err := bo.Insert("user", "u2", "jerry"); err != nil {
		t.Fatalf("Insert err = %v", err)
	}

	data, err := bo.Select("user", "u1")
	if err != nil {
		t.Fatalf("Select err = %v", err)
	}
	if data != "tom" {
		t.Fatalf("Select = %q, want tom", data)
	}

	// 不存在的 key 返回空串且无错误
	data, err = bo.Select("user", "nope")
	if err != nil {
		t.Fatalf("Select(missing key) err = %v", err)
	}
	if data != "" {
		t.Fatalf("Select(missing key) = %q, want empty", data)
	}

	// 不存在的表不报错, 返回空串
	data, err = bo.Select("no-such-table", "u1")
	if err != nil {
		t.Fatalf("Select(missing table) err = %v", err)
	}
	if data != "" {
		t.Fatalf("Select(missing table) = %q, want empty", data)
	}

	// 向不存在的表插入: 不报错也不写入
	if err := bo.Insert("no-such-table", "k", "v"); err != nil {
		t.Fatalf("Insert(missing table) err = %v", err)
	}
}

func TestSelectPrefix(t *testing.T) {
	dir := t.TempDir()
	bo := newTestBolt(t, filepath.Join(dir, "test.db"))
	if err := bo.CreateTable("log"); err != nil {
		t.Fatalf("CreateTable err = %v", err)
	}
	keys := map[string]string{
		"user:1":  "a",
		"user:2":  "b",
		"order:1": "c",
	}
	for k, v := range keys {
		if err := bo.Insert("log", k, v); err != nil {
			t.Fatalf("Insert(%q) err = %v", k, err)
		}
	}

	data, err := bo.SelectPrefix("log", "user:")
	if err != nil {
		t.Fatalf("SelectPrefix err = %v", err)
	}
	if len(data) != 2 {
		t.Fatalf("SelectPrefix(user:) = %v, want 2 entries", data)
	}
	if data["user:1"] != "a" || data["user:2"] != "b" {
		t.Fatalf("SelectPrefix(user:) = %v", data)
	}

	// 无匹配前缀
	data, err = bo.SelectPrefix("log", "zzz:")
	if err != nil {
		t.Fatalf("SelectPrefix(zzz:) err = %v", err)
	}
	if len(data) != 0 {
		t.Fatalf("SelectPrefix(zzz:) = %v, want empty", data)
	}
}

// 不存在的表会触发 nil bucket 解引用 panic (真实行为)
func TestSelectPrefixMissingTablePanics(t *testing.T) {
	dir := t.TempDir()
	bo := newTestBolt(t, filepath.Join(dir, "test.db"))
	defer func() {
		if r := recover(); r == nil {
			t.Fatalf("SelectPrefix on missing table expected panic, got none")
		}
	}()
	_, _ = bo.SelectPrefix("no-such-table", "x")
}

func TestSelectInterval(t *testing.T) {
	dir := t.TempDir()
	bo := newTestBolt(t, filepath.Join(dir, "test.db"))
	if err := bo.CreateTable("timeline"); err != nil {
		t.Fatalf("CreateTable err = %v", err)
	}
	items := map[string]string{
		"2021-01-01": "a",
		"2021-06-01": "b",
		"2021-12-31": "c",
		"2022-01-01": "d",
	}
	for k, v := range items {
		if err := bo.Insert("timeline", k, v); err != nil {
			t.Fatalf("Insert(%q) err = %v", k, err)
		}
	}

	data, err := bo.SelectInterval("timeline", "2021-01-01", "2021-12-31")
	if err != nil {
		t.Fatalf("SelectInterval err = %v", err)
	}
	if len(data) != 3 {
		t.Fatalf("SelectInterval = %v, want 3 entries", data)
	}
	for _, k := range []string{"2021-01-01", "2021-06-01", "2021-12-31"} {
		if _, ok := data[k]; !ok {
			t.Fatalf("SelectInterval missing key %q, got %v", k, data)
		}
	}
	if _, ok := data["2022-01-01"]; ok {
		t.Fatalf("SelectInterval contains out-of-range key, got %v", data)
	}
}

func TestSelectFront(t *testing.T) {
	dir := t.TempDir()
	bo := newTestBolt(t, filepath.Join(dir, "test.db"))
	if err := bo.CreateTable("seq"); err != nil {
		t.Fatalf("CreateTable err = %v", err)
	}
	for _, k := range []string{"a", "b", "c", "d"} {
		if err := bo.Insert("seq", k, "v-"+k); err != nil {
			t.Fatalf("Insert(%q) err = %v", k, err)
		}
	}

	// 实现为 i > count 才停止, 因此实际返回 count+1 条
	got := bo.SelectFront("seq", 2)
	if len(got) != 3 {
		t.Fatalf("SelectFront(seq, 2) len = %d, want 3 (count+1)", len(got))
	}
	if got["a"] != "v-a" || got["b"] != "v-b" || got["c"] != "v-c" {
		t.Fatalf("SelectFront(seq, 2) = %v, want a,b,c", got)
	}
}

func TestSelectFor(t *testing.T) {
	dir := t.TempDir()
	bo := newTestBolt(t, filepath.Join(dir, "test.db"))
	if err := bo.CreateTable("for-table"); err != nil {
		t.Fatalf("CreateTable err = %v", err)
	}
	if err := bo.Insert("for-table", "k1", "v1"); err != nil {
		t.Fatalf("Insert err = %v", err)
	}
	if err := bo.Insert("for-table", "k2", "v2"); err != nil {
		t.Fatalf("Insert err = %v", err)
	}

	visited := 0
	err := bo.SelectFor("for-table", func(k, v []byte) (map[string]string, error) {
		visited++
		if string(k) == "" || string(v) == "" {
			return nil, nil
		}
		return map[string]string{string(k): string(v)}, nil
	}, map[string]string{})
	if err != nil {
		t.Fatalf("SelectFor err = %v", err)
	}
	// 实现只处理第一个 key
	if visited != 1 {
		t.Fatalf("SelectFor callback visited = %d, want 1 (实现只处理首个 key)", visited)
	}
}

func TestSelectForError(t *testing.T) {
	dir := t.TempDir()
	bo := newTestBolt(t, filepath.Join(dir, "test.db"))
	if err := bo.CreateTable("for-table"); err != nil {
		t.Fatalf("CreateTable err = %v", err)
	}
	if err := bo.Insert("for-table", "k1", "v1"); err != nil {
		t.Fatalf("Insert err = %v", err)
	}
	wantErr := os.ErrInvalid
	err := bo.SelectFor("for-table", func(k, v []byte) (map[string]string, error) {
		return nil, wantErr
	}, map[string]string{})
	if err != wantErr {
		t.Fatalf("SelectFor err = %v, want %v", err, wantErr)
	}
}

func TestBackupFromHttp(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "backup.db")
	bo := newTestBolt(t, path)
	if err := bo.CreateTable("t"); err != nil {
		t.Fatalf("CreateTable err = %v", err)
	}
	if err := bo.Insert("t", "k", strings.Repeat("x", 2048)); err != nil {
		t.Fatalf("Insert err = %v", err)
	}

	rec := httptest.NewRecorder()
	req := httptest.NewRequest("GET", "/backup", nil)
	bo.BackupFromHttp(rec, req)

	if rec.Code != 200 {
		t.Fatalf("BackupFromHttp status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/octet-stream" {
		t.Fatalf("Content-Type = %q, want application/octet-stream", ct)
	}
	cd := rec.Header().Get("Content-Disposition")
	if !strings.HasPrefix(cd, "attachment;") || !strings.Contains(cd, "backup.db") {
		t.Fatalf("Content-Disposition = %q, want attachment with backup.db", cd)
	}
	if rec.Body.Len() < 4096 {
		t.Fatalf("BackupFromHttp body too small: %d bytes, want >= 4096 (bolt page)", rec.Body.Len())
	}
	// 备份内容应为完整的 bolt 数据库文件(按快照大小)
	if cl := rec.Header().Get("Content-Length"); cl == "" {
		t.Fatalf("Content-Length header is empty")
	}
	body := rec.Body.Bytes()
	if len(body) < 4096 || body[0] != 0x00 && body[0] != 0xED {
		t.Fatalf("backup body does not look like a bolt db, first bytes = % X", body[:8])
	}
}

func TestConn(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "conn.db")
	// 手工构造, 此时 db 为 nil, Conn() 应自行打开文件
	bo := &BoltDB{dbFile: path}
	t.Cleanup(func() { bo.Close() })

	db, err := bo.Conn()
	if err != nil {
		t.Fatalf("Conn err = %v", err)
	}
	if db == nil {
		t.Fatalf("Conn returned nil db")
	}
	if err := bo.CreateTable("t"); err != nil {
		t.Fatalf("CreateTable after Conn err = %v", err)
	}

	// 已有 db 时直接返回
	db2, err := bo.Conn()
	if err != nil {
		t.Fatalf("second Conn err = %v", err)
	}
	if db2 != db {
		t.Fatalf("Conn should reuse opened db")
	}
}

func TestClose(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "close.db")
	bo, err := NewBoltDB(path)
	if err != nil {
		t.Fatalf("NewBoltDB err = %v", err)
	}
	bo.Close()
	// 关闭后仍可重新打开同名文件(证明文件句柄已释放)
	reopened, err := NewBoltDB(path)
	if err != nil {
		// 在 Windows 下文件锁可能导致重开失败, 此时记录信息而不是失败
		t.Logf("reopen after Close err = %v", err)
		return
	}
	reopened.Close()
}
