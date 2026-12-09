param(
  [string]$InstallDirectory = (Join-Path $env:APPDATA "LISA\voice"),
  [switch]$Force
)

$ErrorActionPreference = "Stop"
$engineRevision = "4e822c9036be2eb0e47ef556df32a818bb1572ef"
$engineRelease = "4.1.0"
$engineRelativePath = "windows-x86_64/cactus.exe"
$manifestUrl = "https://huggingface.co/Cactus-Compute/cactus/resolve/$engineRevision/releases/$engineRelease/manifest.json"
$modelUrl = "https://huggingface.co/udgamlabs/Shruti/resolve/main/shruti.cact?download=true"
$modelSha256 = "b189e954aaed4a9fd41acbad3ac05e486381e96325b22a4c695b9ea5153d7065"

if ($env:APPDATA -eq "" -and $PSBoundParameters.ContainsKey("InstallDirectory") -eq $false) {
  throw "APPDATA is not set. Pass -InstallDirectory to choose a destination."
}
if ($PSVersionTable.PSVersion.Major -lt 7) {
  [Net.ServicePointManager]::SecurityProtocol = [Net.SecurityProtocolType]::Tls12
}
New-Item -ItemType Directory -Path $InstallDirectory -Force | Out-Null
$manifestPath = Join-Path $env:TEMP ("lisa-cactus-manifest-" + [guid]::NewGuid().ToString("N") + ".json")
try {
  Invoke-WebRequest -Uri $manifestUrl -OutFile $manifestPath
  $manifest = Get-Content -LiteralPath $manifestPath -Raw | ConvertFrom-Json
  $entry = $manifest.files.PSObject.Properties[$engineRelativePath]
  if (-not $entry -or -not $entry.Value.sha256) {
    throw "The official Cactus manifest has no SHA-256 entry for $engineRelativePath."
  }
  $downloads = @(
    @{ Name = "cactus.exe"; Url = "https://huggingface.co/Cactus-Compute/cactus/resolve/$engineRevision/releases/$engineRelease/$engineRelativePath"; Sha256 = $entry.Value.sha256 },
    @{ Name = "shruti.cact"; Url = $modelUrl; Sha256 = $modelSha256 }
  )
  foreach ($item in $downloads) {
    $destination = Join-Path $InstallDirectory $item.Name
    if ((Test-Path -LiteralPath $destination) -and -not $Force) {
      $existing = (Get-FileHash -LiteralPath $destination -Algorithm SHA256).Hash.ToLowerInvariant()
      if ($existing -eq $item.Sha256) { Write-Output "$($item.Name) already verified."; continue }
      throw "$destination exists but its checksum does not match. Use -Force to replace it."
    }
    $partial = "$destination.part"
    try {
      Write-Output "Downloading $($item.Name)..."
      Invoke-WebRequest -Uri $item.Url -OutFile $partial
      $actual = (Get-FileHash -LiteralPath $partial -Algorithm SHA256).Hash.ToLowerInvariant()
      if ($actual -ne $item.Sha256) { throw "Checksum mismatch for $($item.Name): $actual" }
      Move-Item -LiteralPath $partial -Destination $destination -Force
    } finally {
      if (Test-Path -LiteralPath $partial) { Remove-Item -LiteralPath $partial -Force }
    }
  }
  Write-Output "Shruti Hindi and the documented Cactus Windows x64 runner are installed and checksum verified in $InstallDirectory"
} finally {
  Remove-Item -LiteralPath $manifestPath -Force -ErrorAction SilentlyContinue
}
