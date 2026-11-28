# pg-cli

Small PostgreSQL CLI in Go. Its pure-Go driver is compiled into the binary; no libpq is needed at runtime.

## Build

Run `sh ./build-linux.sh` on Linux or `.\build-windows.ps1` in Windows PowerShell. Both require Go on `PATH` and build with `CGO_ENABLED=0`. Binaries go in `out/`; Go source is in `cmd/pg-cli`.

## Use

Use `-W` to enter a hidden password before connecting:

```powershell
.\out\pg-cli.exe -h db.example.com -U app -d appdb -W
```

```sh
./out/pg-cli -h db.example.com -U app -d appdb -W
```

`-W` prompts even when `PGPASSWORD` is set and requires a terminal. Without `-W`, set `PGPASSWORD` in the same terminal if your server requires a password. In PowerShell:

```powershell
$secret = Read-Host 'Password' -AsSecureString
$env:PGPASSWORD = [System.Net.NetworkCredential]::new('', $secret).Password
.\out\pg-cli.exe -h db.example.com -U app -d appdb
```

In Bash:

```sh
read -rsp 'Password: ' PGPASSWORD
echo
export PGPASSWORD
./out/pg-cli -h db.example.com -U app -d appdb
```

Enter the password when prompted; it will not appear on screen. `PGPASSWORD` is optional when the server allows a connection without one.

To supply a literal password instead, run `$env:PGPASSWORD = 'your-password'` in PowerShell or `export PGPASSWORD='your-password'` in Bash before connecting. Replace the placeholder with your password. No CLI flag or argument accepts a password string; a literal shell command may leave it in shell history.

Other examples:

```sh
./out/pg-cli -h db.example.com -p 5432 -U app -d appdb
./out/pg-cli -h db.example.com -U app -d appdb -c "SELECT 1;"
./out/pg-cli -h db.example.com -U app -d appdb -f queries.sql
./out/pg-cli -h db.example.com -U app -d appdb --csv -c "SELECT * FROM employees;" > employees.csv
```

On Windows PowerShell, use `.\out\pg-cli.exe` in place of `./out/pg-cli`. `PGUSER` and `PGDATABASE` can replace `-U` and `-d`. A positional database name can replace `-d`. Use `\q` to quit the interactive prompt. `--csv` writes only query data to stdout; errors go to stderr. The first version has no command history or completion.

## Flags

| Flag | Purpose |
| --- | --- |
| `-h host` | Database host (default `localhost`) |
| `-p port` | Database port (default `5432`) |
| `-U user` | Database user (or `PGUSER`) |
| `-d database` | Database name (or `PGDATABASE`; one positional name also works) |
| `-W` | Force a hidden password prompt; overrides `PGPASSWORD` |
| `-c SQL` | Run SQL and exit |
| `-f file` | Run SQL from a file and exit |
| `--csv` | Write query results as CSV |
| `--help` | Show help |

`-c` and `-f` cannot be used together. Run `./out/pg-cli --help` to see the built-in flag list.
