package main

import (
	"bufio"
	"database/sql"
	"encoding/csv"
	"errors"
	"flag"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"strconv"
	"strings"
	"text/tabwriter"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"
	"golang.org/x/term"
)

func main() {
	if err := run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr); err != nil {
		fmt.Fprintln(os.Stderr, "pg-cli:", err)
		os.Exit(1)
	}
}

func run(args []string, in io.Reader, out, stderr io.Writer) error {
	flags := flag.NewFlagSet("pg-cli", flag.ContinueOnError)
	flags.SetOutput(stderr)
	host := flags.String("h", "localhost", "database host")
	port := flags.Int("p", 5432, "database port")
	user := flags.String("U", os.Getenv("PGUSER"), "database user (or PGUSER)")
	database := flags.String("d", os.Getenv("PGDATABASE"), "database name (or PGDATABASE)")
	command := flags.String("c", "", "execute SQL and exit")
	file := flags.String("f", "", "execute SQL file and exit")
	csvOutput := flags.Bool("csv", false, "write query results as CSV")
	promptPassword := flags.Bool("W", false, "force password prompt")
	help := flags.Bool("help", false, "show help")
	if err := flags.Parse(args); err != nil {
		return err
	}
	if *help {
		fmt.Fprintln(out, "Usage: pg-cli [-h host] [-p port] -U user -d database [-W] [-c SQL | -f file] [--csv]")
		fmt.Fprintln(out, "Password: -W prompts; otherwise PGPASSWORD is optional. Interactive commands: \\q, \\help.")
		flags.SetOutput(out)
		flags.PrintDefaults()
		return nil
	}
	if flags.NArg() > 1 || (flags.NArg() == 1 && *database != "") {
		return errors.New("provide one database name via -d or a positional argument")
	}
	if flags.NArg() == 1 {
		*database = flags.Arg(0)
	}
	if *command != "" && *file != "" {
		return errors.New("-c and -f cannot be used together")
	}
	if *user == "" || *database == "" || *host == "" || *port < 1 || *port > 65535 {
		return errors.New("valid -h, -p, -U and -d values are required; see --help")
	}
	password := os.Getenv("PGPASSWORD")
	if *promptPassword {
		var err error
		password, err = readPassword(os.Stdin, stderr)
		if err != nil {
			return err
		}
	}
	dsn := url.URL{Scheme: "postgres", Host: net.JoinHostPort(*host, strconv.Itoa(*port)), Path: "/" + *database}
	if password != "" {
		dsn.User = url.UserPassword(*user, password)
	} else {
		dsn.User = url.User(*user)
	}
	db, err := sql.Open("pgx", dsn.String())
	if err != nil {
		return err
	}
	defer db.Close()
	if err := db.Ping(); err != nil {
		return err
	}
	db.SetMaxOpenConns(1)

	if *file != "" {
		f, err := os.Open(*file)
		if err != nil {
			return err
		}
		defer f.Close()
		in = f
	}
	if *command != "" {
		in = strings.NewReader(*command)
	}
	interactive := *command == "" && *file == "" && in == os.Stdin
	return readSQL(db, in, out, stderr, interactive, *csvOutput)
}

func readPassword(terminal *os.File, out io.Writer) (string, error) {
	fd := int(terminal.Fd())
	if !term.IsTerminal(fd) {
		return "", errors.New("-W requires a terminal")
	}
	fmt.Fprint(out, "Password: ")
	password, err := term.ReadPassword(fd)
	fmt.Fprintln(out)
	if err != nil {
		return "", fmt.Errorf("read password: %w", err)
	}
	return string(password), nil
}

func readSQL(db *sql.DB, in io.Reader, out, stderr io.Writer, interactive, csvOutput bool) error {
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), 10*1024*1024)
	var pending strings.Builder
	var failed bool
	promptOut := out
	if csvOutput {
		promptOut = stderr
	}
	for {
		if interactive {
			if pending.Len() == 0 {
				fmt.Fprint(promptOut, "pg=> ")
			} else {
				fmt.Fprint(promptOut, "pg-> ")
			}
		}
		if !scanner.Scan() {
			break
		}
		line := scanner.Text()
		if pending.Len() == 0 {
			switch strings.TrimSpace(line) {
			case "\\q", "\\quit":
				return nil
			case "\\help":
				fmt.Fprintln(promptOut, "Enter SQL ending in ;. \\q quits.")
				continue
			}
		}
		pending.WriteString(line)
		pending.WriteByte('\n')
		statements, rest := splitSQL(pending.String())
		pending.Reset()
		pending.WriteString(rest)
		for _, stmt := range statements {
			if err := execute(db, stmt, out, csvOutput); err != nil {
				fmt.Fprintln(stderr, err)
				failed = true
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if strings.TrimSpace(pending.String()) != "" {
		if err := execute(db, strings.TrimSpace(pending.String()), out, csvOutput); err != nil {
			fmt.Fprintln(stderr, err)
			failed = true
		}
	}
	if failed {
		return errors.New("one or more statements failed")
	}
	return nil
}

func trimLeadingComments(s string) string {
	for {
		s = strings.TrimSpace(s)
		switch {
		case strings.HasPrefix(s, "--"):
			i := strings.IndexByte(s, '\n')
			if i < 0 {
				return ""
			}
			s = s[i+1:]
		case strings.HasPrefix(s, "/*"):
			i := strings.Index(s, "*/")
			if i < 0 {
				return ""
			}
			s = s[i+2:]
		default:
			return s
		}
	}
}

func splitSQL(s string) ([]string, string) {
	var statements []string
	start, quote := 0, byte(0)
	dollar := ""
	lineComment, blockComment := false, false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if lineComment {
			if c == '\n' {
				lineComment = false
			}
			continue
		}
		if blockComment {
			if c == '*' && i+1 < len(s) && s[i+1] == '/' {
				blockComment = false
				i++
			}
			continue
		}
		if dollar != "" {
			if strings.HasPrefix(s[i:], dollar) {
				i += len(dollar) - 1
				dollar = ""
			}
			continue
		}
		if quote != 0 {
			if c == quote {
				if i+1 < len(s) && s[i+1] == quote {
					i++
				} else {
					quote = 0
				}
			}
			continue
		}
		switch {
		case c == '-' && i+1 < len(s) && s[i+1] == '-':
			lineComment = true
			i++
		case c == '/' && i+1 < len(s) && s[i+1] == '*':
			blockComment = true
			i++
		case c == '\'' || c == '"':
			quote = c
		case c == '$':
			if end := strings.IndexByte(s[i+1:], '$'); end >= 0 {
				tag := s[i+1 : i+1+end]
				if strings.IndexFunc(tag, func(r rune) bool {
					return r != '_' && (r < '0' || r > '9') && (r < 'A' || r > 'Z') && (r < 'a' || r > 'z')
				}) < 0 {
					dollar = s[i : i+end+2]
					i += len(dollar) - 1
				}
			}
		case c == ';':
			if stmt := strings.TrimSpace(s[start:i]); stmt != "" {
				statements = append(statements, stmt)
			}
			start = i + 1
		}
	}
	return statements, s[start:]
}

func execute(db *sql.DB, statement string, out io.Writer, csvOutput bool) error {
	statement = trimLeadingComments(statement)
	fields := strings.Fields(statement)
	if len(fields) == 0 {
		return nil
	}
	if strings.EqualFold(fields[0], "SELECT") || strings.EqualFold(fields[0], "WITH") || strings.EqualFold(fields[0], "SHOW") || strings.EqualFold(fields[0], "TABLE") || strings.EqualFold(fields[0], "VALUES") || strings.EqualFold(fields[0], "EXPLAIN") {
		rows, err := db.Query(statement)
		if err != nil {
			return err
		}
		defer rows.Close()
		columns, err := rows.Columns()
		if err != nil {
			return err
		}
		var csvWriter *csv.Writer
		var tableWriter *tabwriter.Writer
		if csvOutput {
			csvWriter = csv.NewWriter(out)
			if err := csvWriter.Write(columns); err != nil {
				return err
			}
		} else {
			tableWriter = tabwriter.NewWriter(out, 0, 4, 2, ' ', 0)
			fmt.Fprintln(tableWriter, strings.Join(columns, "\t"))
		}
		values := make([]any, len(columns))
		pointers := make([]any, len(columns))
		for i := range values {
			pointers[i] = &values[i]
		}
		for rows.Next() {
			if err := rows.Scan(pointers...); err != nil {
				return err
			}
			record := make([]string, len(values))
			for i, value := range values {
				switch v := value.(type) {
				case nil:
					if !csvOutput {
						record[i] = "NULL"
					}
				case []byte:
					record[i] = string(v)
				case time.Time:
					record[i] = v.Format(time.RFC3339Nano)
				default:
					record[i] = fmt.Sprint(v)
				}
			}
			if csvOutput {
				if err := csvWriter.Write(record); err != nil {
					return err
				}
			} else {
				fmt.Fprintln(tableWriter, strings.Join(record, "\t"))
			}
		}
		if err := rows.Err(); err != nil {
			return err
		}
		if csvOutput {
			csvWriter.Flush()
			return csvWriter.Error()
		}
		return tableWriter.Flush()
	}
	result, err := db.Exec(statement)
	if err != nil {
		return err
	}
	if csvOutput {
		return nil
	}
	if count, err := result.RowsAffected(); err == nil {
		fmt.Fprintln(out, strconv.FormatInt(count, 10), "rows affected")
	} else {
		fmt.Fprintln(out, "OK")
	}
	return nil
}
