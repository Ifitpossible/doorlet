# Fetches one fixed version of pocketlink into your own cache folder, checks it,
# and runs it.
# No administrator rights. Works in Windows PowerShell 5.1 and PowerShell 7.
& {
    $ErrorActionPreference = 'Stop'
    $ProgressPreference = 'SilentlyContinue'
    [Net.ServicePointManager]::SecurityProtocol = [Net.ServicePointManager]::SecurityProtocol -bor [Net.SecurityProtocolType]::Tls12

    $version = '@VERSION@'
    $sums = '@SUMS@'

    $base = $env:POCKETLINK_BASE
    if (-not $base) { $base = "https://github.com/Ifitpossible/pocketlink/releases/download/$version" }
    $cache = $env:POCKETLINK_CACHE
    if (-not $cache) { $cache = Join-Path $env:LOCALAPPDATA 'pocketlink' }

    # A 32-bit shell on 64-bit Windows reports the real one in the second variable.
    $cpu = $env:PROCESSOR_ARCHITEW6432
    if (-not $cpu) { $cpu = $env:PROCESSOR_ARCHITECTURE }
    $arch = @{ AMD64 = 'amd64'; ARM64 = 'arm64'; x86 = '386' }[$cpu]
    if (-not $arch) { throw "pocketlink: this processor is not supported: $cpu" }
    $name = "pocketlink-windows-$arch.exe"

    $line = @($sums -split '\r?\n' | Where-Object { ($_ -split '\s+')[1] -eq $name })
    if ($line.Count -ne 1) { throw "pocketlink: no checksum for $name" }
    $want = ($line[0] -split '\s+')[0]

    New-Item -ItemType Directory -Force -Path $cache | Out-Null
    $program = Join-Path $cache $name
    if (-not (Test-Path $program) -or (Get-FileHash -Algorithm SHA256 $program).Hash -ne $want) {
        Write-Host "Downloading pocketlink $version from $base ..."
        $new = Join-Path $cache ([Guid]::NewGuid().ToString() + '.new')
        try {
            Invoke-WebRequest -UseBasicParsing -Uri "$base/$name" -OutFile $new
            if ((Get-FileHash -Algorithm SHA256 $new).Hash -ne $want) {
                throw 'pocketlink: the download does not match its checksum; nothing was run'
            }
            Move-Item -Force $new $program
        } finally {
            if (Test-Path $new) { Remove-Item -Force $new }
        }
    }
    $before = $env:POCKETLINK_CACHE
    $env:POCKETLINK_CACHE = $cache
    try { & $program @args } finally { $env:POCKETLINK_CACHE = $before }
} @args
