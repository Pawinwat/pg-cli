$ErrorActionPreference = 'Stop'
$oldCgo = $env:CGO_ENABLED
Push-Location $PSScriptRoot
try {
    $env:CGO_ENABLED = '0'
    New-Item -ItemType Directory -Path out -Force | Out-Null
    go build -o out/pg-cli.exe ./cmd/pg-cli
    if ($LASTEXITCODE -ne 0) { throw "go build failed with exit code $LASTEXITCODE" }
} finally {
    $env:CGO_ENABLED = $oldCgo
    Pop-Location
}
