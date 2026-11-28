package main

import (
	"bytes"
	"database/sql"
	"database/sql/driver"
	"errors"
	"io"
	"os"
	"reflect"
	"strings"
	"testing"
)

func TestPasswordPromptRequiresTerminal(t *testing.T) {
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	defer writer.Close()
	stdin := os.Stdin
	os.Stdin = reader
	defer func() { os.Stdin = stdin }()
	t.Setenv("PGPASSWORD", "already-set")

	err = run([]string{"-U", "app", "-d", "appdb", "-W"}, strings.NewReader(""), io.Discard, io.Discard)
	if err == nil || !strings.Contains(err.Error(), "-W requires a terminal") {
		t.Fatalf("run with -W and piped input: %v", err)
	}
}

func TestSplitSQL(t *testing.T) {
	statements, rest := splitSQL("select 'a;''b' from dual; -- ignored ;\nselect 2 /* ; */ from dual; select 3")
	want := []string{"select 'a;''b' from dual", "-- ignored ;\nselect 2 /* ; */ from dual"}
	if !reflect.DeepEqual(statements, want) || rest != " select 3" {
		t.Fatalf("statements = %#v, rest = %q", statements, rest)
	}
}

func TestDollarQuotedSQL(t *testing.T) {
	statements, rest := splitSQL("CREATE FUNCTION f() RETURNS text AS $$ BEGIN RETURN 'a;b'; END $$ LANGUAGE plpgsql; SELECT 1;")
	if len(statements) != 2 || rest != " " && rest != "" {
		t.Fatalf("statements = %#v, rest = %q", statements, rest)
	}
}

func TestTrimLeadingComments(t *testing.T) {
	if got := trimLeadingComments("-- hello\n/* note */ SELECT 1 FROM dual"); got != "SELECT 1 FROM dual" {
		t.Fatalf("got %q", got)
	}
}

func TestCSVOutput(t *testing.T) {
	sql.Register("csv-test", csvTestDriver{})
	db, err := sql.Open("csv-test", "")
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	var out bytes.Buffer
	if err := execute(db, "SELECT * FROM dual", &out, true); err != nil {
		t.Fatal(err)
	}
	want := "NAME,OPTIONAL,N\n\"a,\"\"b\"\"\nline\",,3\n"
	if out.String() != want {
		t.Fatalf("CSV = %q, want %q", out.String(), want)
	}
	out.Reset()
	if err := execute(db, "DELETE FROM t", &out, true); err != nil || out.Len() != 0 {
		t.Fatalf("non-query CSV output = %q, err = %v", out.String(), err)
	}
}

type csvTestDriver struct{}

func (csvTestDriver) Open(string) (driver.Conn, error) { return csvTestConn{}, nil }

type csvTestConn struct{}

func (csvTestConn) Prepare(string) (driver.Stmt, error) { return csvTestStmt{}, nil }
func (csvTestConn) Close() error                        { return nil }
func (csvTestConn) Begin() (driver.Tx, error)           { return nil, errors.New("unused") }

type csvTestStmt struct{}

func (csvTestStmt) Close() error  { return nil }
func (csvTestStmt) NumInput() int { return 0 }
func (csvTestStmt) Exec([]driver.Value) (driver.Result, error) {
	return driver.RowsAffected(1), nil
}
func (csvTestStmt) Query([]driver.Value) (driver.Rows, error) { return &csvTestRows{}, nil }

type csvTestRows struct{ read bool }

func (csvTestRows) Columns() []string { return []string{"NAME", "OPTIONAL", "N"} }
func (csvTestRows) Close() error      { return nil }
func (r *csvTestRows) Next(dest []driver.Value) error {
	if r.read {
		return io.EOF
	}
	r.read = true
	dest[0], dest[1], dest[2] = []byte("a,\"b\"\nline"), nil, int64(3)
	return nil
}
