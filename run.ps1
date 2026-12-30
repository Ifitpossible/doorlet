# Fetches one fixed version of doorlet into your own cache folder, checks it,
# and runs it.
# No administrator rights. Works in Windows PowerShell 5.1 and PowerShell 7.
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    if (Test-Path Variable:psISE) { throw 'doorlet: you could not type the number in PowerShell ISE. Use a normal PowerShell or cmd window.' }

    $version = '@VERSION@'
    $sums = '@SUMS@'

    $base = $env:DOORLET_BASE
    if (-not $base) { $base = "https://github.com/Ifitpossible/doorlet/releases/download/$version" }
    $cache = $env:DOORLET_CACHE
    if (-not $cache) { $cache = Join-Path $env:LOCALAPPDATA 'doorlet' }

    # A 32-bit shell on 64-bit Windows reports the real one in the second variable.
    $cpu = $env:PROCESSOR_ARCHITEW6432
    if (-not $cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
    $arch = @{ AMD64 = 'amd64'; ARM64 = 'arm64'; x86 = '386' }[$cpu]
    if (-not $arch) { throw "doorlet: this processor is not supported: $cpu" }
    $name = "doorlet-windows-$arch.exe"

    $line = @($sums -split '\r?\n' | Where-Object { ($_ -split '\s+')[1] -eq $name })
    if ($line.Count -ne 1) { throw "doorlet: no checksum for $name" }
    $want = ($line[0] -split '\s+')[0]

    # Not Get-FileHash: Windows PowerShell cannot find it when PowerShell 7 is among
    # the programs that started it.
    function Get-Sum($path) {
        $file = [IO.File]::OpenRead($path)
        $sha = [Security.Cryptography.SHA256]::Create()
        try { ([BitConverter]::ToString($sha.ComputeHash($file)) -replace '-').ToLower() } finally { $sha.Dispose(); $file.Dispose() }
    }

    # The full path, because .NET has a current folder of its own.
    $cache = (New-Item -ItemType Directory -Force -Path $cache).FullName
    $program = Join-Path $cache $name
    if (-not (Test-Path $program) -or (Get-Sum $program) -ne $want) {
        Write-Host "Downloading doorlet $version from $base ..."
        $new = Join-Path $cache ([Guid]::NewGuid().ToString() + '.new')
        try {
            Invoke-WebRequest -UseBasicParsing -Uri "$base/$name" -OutFile $new
            if ((Get-Sum $new) -ne $want) {
                throw 'doorlet: the download does not match its checksum; nothing was run'
            }
            Move-Item -Force $new $program
        } finally {
            if (Test-Path $new) { Remove-Item -Force $new }
        }
    }
    $before = $env:DOORLET_CACHE
    $env:DOORLET_CACHE = $cache
    try { & $program @args } finally { $env:DOORLET_CACHE = $before }
} @args
