$ErrorActionPreference = 'Stop'
Set-Location -LiteralPath $PSScriptRoot
$hostPath = Join-Path $PSScriptRoot 'prebuilt\PCM26_Race_Modifier.host.exe'
$expected = (Get-Content -LiteralPath (Join-Path $PSScriptRoot 'prebuilt\SHA256.txt') -Raw).Trim()
if ((Get-FileHash -LiteralPath $hostPath -Algorithm SHA256).Hash -ne $expected) { throw 'Host checksum mismatch.' }
$temp = Join-Path ([IO.Path]::GetTempPath()) ('PCM26-WV2-' + [Guid]::NewGuid().ToString('N'))
New-Item -ItemType Directory -Path $temp | Out-Null
try {
    $url = 'https://api.nuget.org/v3-flatcontainer/microsoft.web.webview2/1.0.2903.40/microsoft.web.webview2.1.0.2903.40.nupkg'
    $pkg = Join-Path $temp 'webview2.zip'
    [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
    Write-Host '[1/3] Downloading official Microsoft WebView2 SDK loader...'
    Invoke-WebRequest -UseBasicParsing -Uri $url -OutFile $pkg
    Add-Type -AssemblyName System.IO.Compression.FileSystem
    $archive = [IO.Compression.ZipFile]::OpenRead($pkg)
    try {
        $entry = $archive.GetEntry('build/native/x64/WebView2Loader.dll')
        if ($null -eq $entry) { $entry = $archive.GetEntry('runtimes/win-x64/native/WebView2Loader.dll') }
        if ($null -eq $entry) { throw 'x64 WebView2Loader.dll not found in official SDK.' }
        $dllPath = Join-Path $temp 'WebView2Loader.dll'
        [IO.Compression.ZipFileExtensions]::ExtractToFile($entry,$dllPath,$false)
    } finally { $archive.Dispose() }
    $signature = Get-AuthenticodeSignature -LiteralPath $dllPath
    if ($signature.Status -ne 'Valid' -or $null -eq $signature.SignerCertificate -or $signature.SignerCertificate.Subject -notmatch 'Microsoft Corporation') {
        throw ('Microsoft loader signature could not be verified: ' + $signature.Status)
    }
    $dll = [IO.File]::ReadAllBytes($dllPath)
    if ($dll.Length -lt 1024 -or $dll.Length -gt 8388608 -or [BitConverter]::ToUInt16($dll,0) -ne 0x5A4D) { throw 'Invalid loader PE.' }
    $pe = [BitConverter]::ToInt32($dll,60)
    if ($pe -lt 64 -or $pe -gt ($dll.Length - 6) -or [BitConverter]::ToUInt32($dll,$pe) -ne 0x4550 -or [BitConverter]::ToUInt16($dll,$pe+4) -ne 0x8664) { throw 'Expected x64 Microsoft loader.' }
    Write-Host '[2/3] Packing the native EXE (no .NET SDK, no Go SDK)...'
    $release = Join-Path $PSScriptRoot 'Release'
    New-Item -ItemType Directory -Force -Path $release | Out-Null
    $out = Join-Path $release 'PCM26_Race_Modifier.exe'
    $outTmp = $out + '.tmp'
    Copy-Item -LiteralPath $hostPath -Destination $outTmp -Force
    $sha = [Security.Cryptography.SHA256]::Create()
    try { $hash = $sha.ComputeHash($dll) } finally { $sha.Dispose() }
    $stream = [IO.File]::Open($outTmp,[IO.FileMode]::Append,[IO.FileAccess]::Write,[IO.FileShare]::None)
    try {
        $stream.Write($dll,0,$dll.Length)
        $stream.Write($hash,0,$hash.Length)
        $size = [BitConverter]::GetBytes([UInt64]$dll.Length)
        $stream.Write($size,0,$size.Length)
        $magic = [Text.Encoding]::ASCII.GetBytes('PCM26WV2LOADER01')
        $stream.Write($magic,0,$magic.Length)
    } finally { $stream.Dispose() }
    Move-Item -LiteralPath $outTmp -Destination $out -Force
    $digest = (Get-FileHash -LiteralPath $out -Algorithm SHA256).Hash
    Write-Host ('[3/3] Done. Size: {0:N2} MiB; SHA256: {1}' -f ((Get-Item -LiteralPath $out).Length/1MB),$digest)
    Write-Host 'Send only Release\PCM26_Race_Modifier.exe. Microsoft WebView2 Evergreen Runtime x64 is still required.'
} finally { Remove-Item -LiteralPath $temp -Recurse -Force -ErrorAction SilentlyContinue }
