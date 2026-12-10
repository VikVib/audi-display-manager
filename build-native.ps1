$ErrorActionPreference = 'Stop'
if (-not (Get-Command go -ErrorAction SilentlyContinue)) {
    throw 'Install Go for Windows before building.'
}
$env:GOOS = 'windows'
$env:GOARCH = 'amd64'
$env:CGO_ENABLED = '0'
$module = Join-Path $PSScriptRoot 'relay'
$release = Join-Path $PSScriptRoot 'release'
$resource = Join-Path $module 'resources_windows_amd64.syso'
$setupResource = Join-Path $module 'setup/resources_windows_amd64.syso'
$payload = Join-Path $module 'setup/manager.exe.gz'
$manager = Join-Path $release 'Audi Display Manager.exe'
$installer = Join-Path $release 'Audi Display Manager Setup.exe'
New-Item -ItemType Directory -Force $release | Out-Null
& go install github.com/akavel/rsrc@v0.10.2
if ($LASTEXITCODE) { throw 'Could not build the Windows resource compiler.' }
$bin = go env GOBIN
if (-not $bin) { $bin = Join-Path (go env GOPATH) 'bin' }
& (Join-Path $bin 'rsrc.exe') -arch amd64 -manifest (Join-Path $module 'internal/branding/app.manifest') -ico (Join-Path $module 'internal/branding/app.ico') -o $resource
if ($LASTEXITCODE) { throw 'Could not add the Windows application resources.' }
Copy-Item -LiteralPath $resource -Destination $setupResource -Force

Push-Location $module
try {
    & go build -trimpath -ldflags '-s -w -H windowsgui -X main.desktopBuild=1' -o $manager .
    if ($LASTEXITCODE) { throw 'The manager build failed.' }
    $source = [IO.File]::OpenRead($manager)
    $blob = [IO.File]::Create($payload)
    $gzip = [IO.Compression.GZipStream]::new($blob,[IO.Compression.CompressionLevel]::Optimal)
    try { $source.CopyTo($gzip) } finally { $gzip.Dispose(); $blob.Dispose(); $source.Dispose() }
    & go build -tags setup -trimpath -ldflags '-s -w -H windowsgui' -o $installer ./setup
    if ($LASTEXITCODE) { throw 'The installer build failed.' }
} finally {
    Pop-Location
}
