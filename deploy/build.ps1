$ErrorActionPreference='Stop'
Push-Location (Split-Path $PSScriptRoot -Parent)
$oldOS=$env:GOOS
$oldArch=$env:GOARCH
$oldCGO=$env:CGO_ENABLED
try {
    npm --prefix web ci
    if ($LASTEXITCODE) { throw 'npm ci failed' }
    npm --prefix web run build
    if ($LASTEXITCODE) { throw 'Web build failed' }
    go test ./...
    if ($LASTEXITCODE) { throw 'Tests failed' }
    New-Item -ItemType Directory -Force bin | Out-Null
    $env:CGO_ENABLED='0'
    $env:GOOS='linux'
    foreach ($arch in 'amd64','arm64') {
        $env:GOARCH=$arch
        $out="bin/homerunding-linux-$arch"
        go build -trimpath -ldflags '-s -w' -o $out .
        if ($LASTEXITCODE) { throw "Build failed for $arch" }
        Get-FileHash $out
    }
} finally {
    $env:GOOS=$oldOS
    $env:GOARCH=$oldArch
    $env:CGO_ENABLED=$oldCGO
    Pop-Location
}
