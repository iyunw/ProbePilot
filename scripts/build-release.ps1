$ErrorActionPreference = 'Stop'
Push-Location (Join-Path $PSScriptRoot '..')
$oldOS = $env:GOOS
$oldArch = $env:GOARCH
$oldCGO = $env:CGO_ENABLED
try {
    New-Item -ItemType Directory -Force deploy/releases | Out-Null
    $env:CGO_ENABLED = '0'
    foreach ($target in @(@('linux','amd64'), @('linux','arm64'), @('windows','amd64'))) {
        $env:GOOS = $target[0]
        $env:GOARCH = $target[1]
        $name = "probepilot-$($target[0])-$($target[1])"
        if ($target[0] -eq 'windows') { $name += '.exe' }
        go build -buildvcs=false -o "deploy/releases/$name" .
        if ($LASTEXITCODE -ne 0) { throw "Build failed for $name" }
    }
} finally {
    $env:GOOS = $oldOS
    $env:GOARCH = $oldArch
    $env:CGO_ENABLED = $oldCGO
    Pop-Location
}
