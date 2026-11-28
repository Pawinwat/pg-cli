# pg-cli

Small PostgreSQL CLI in Go. Its pure-Go driver is compiled into the binary; no libpq is needed at runtime.

## Build

Run `sh ./build-linux.sh` on Linux or `.\build-windows.ps1` in Windows PowerShell. Both require Go on `PATH` and build with `CGO_ENABLED=0`. Binaries go in `out/`; Go source is in `cmd/pg-cli`.

## Use

If your server requires a password, set it in the same terminal before connecting. In PowerShell:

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

Enter the password when prompted; it will not appear on screen. `PGPASSWORD` is optional when the server allows a connection without one. The CLI itself does not prompt for a password. Other examples:

```sh
./out/pg-cli -h db.example.com -p 5432 -U app -d appdb
./out/pg-cli -h db.example.com -U app -d appdb -c "SELECT 1;"
./out/pg-cli -h db.example.com -U app -d appdb -f queries.sql
./out/pg-cli -h db.example.com -U app -d appdb --csv -c "SELECT * FROM employees;" > employees.csv
```

On Windows PowerShell, use `.\out\pg-cli.exe` in place of `./out/pg-cli`. `PGUSER` and `PGDATABASE` can replace `-U` and `-d`. A positional database name can replace `-d`. Use `\q` to quit the interactive prompt. `--csv` writes only query data to stdout; errors go to stderr. The first version has no command history or completion.
