# LISA Windows GSMTC + CoreAudio Volume + Desktop Media Automation
param(
  [Parameter(Mandatory = $true)][string]$Action
)

$ErrorActionPreference = 'Stop'
$script:Response = @{ ok = $true }

function Write-Response {
  $script:Response | ConvertTo-Json -Depth 8 -Compress
}

$script:Params = @{}
if ($env:LISA_MEDIA_PARAMS) {
  try { $script:Params = $env:LISA_MEDIA_PARAMS | ConvertFrom-Json } catch { $script:Params = @{} }
}

function Get-Param($name, $default = $null) {
  if ($script:Params -is [System.Collections.IDictionary]) {
    if ($script:Params.ContainsKey($name)) { return $script:Params[$name] }
  } else {
    $prop = $script:Params.PSObject.Properties[$name]
    if ($prop) { return $prop.Value }
  }
  return $default
}

$coreAudioCode = @"
using System;
using System.Runtime.InteropServices;

public static class LisaCoreAudio {
  [ComImport, Guid("BCDE0395-E52F-467C-8E3D-C4579291692E")]
  private class MMDeviceEnumerator {}

  [Guid("A95664D2-9614-4F35-A746-DE8DB63617E6"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
  private interface IMMDeviceEnumerator {
    int EnumAudioEndpoints(int dataFlow, int dwStateMask, out IntPtr ppDevices);
    int GetDefaultAudioEndpoint(int dataFlow, int role, out IMMDevice ppEndpoint);
  }

  [Guid("D666063F-1587-4E43-81F1-B948E807363F"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
  private interface IMMDevice {
    int Activate(ref Guid iid, int dwClsCtx, IntPtr pActivationParams, [MarshalAs(UnmanagedType.IUnknown)] out object ppInterface);
  }

  [Guid("5CDF2C82-841E-4546-9722-0CF74078229A"), InterfaceType(ComInterfaceType.InterfaceIsIUnknown)]
  private interface IAudioEndpointVolume {
    int RegisterControlChangeNotify(IntPtr pNotify);
    int UnregisterControlChangeNotify(IntPtr pNotify);
    int GetChannelCount(out uint pnChannelCount);
    int SetMasterVolumeLevel(float fLevelDB, ref Guid pguidEventContext);
    int SetMasterVolumeLevelScalar(float fLevel, ref Guid pguidEventContext);
    int GetMasterVolumeLevel(out float pfLevelDB);
    int GetMasterVolumeLevelScalar(out float pfLevel);
    int SetChannelVolumeLevel(uint nChannel, float fLevelDB, ref Guid pguidEventContext);
    int SetChannelVolumeLevelScalar(uint nChannel, float fLevel, ref Guid pguidEventContext);
    int GetChannelVolumeLevel(uint nChannel, out float pfLevelDB);
    int GetChannelVolumeLevelScalar(uint nChannel, out float pfLevel);
    int SetMute([MarshalAs(UnmanagedType.Bool)] bool bMute, ref Guid pguidEventContext);
    int GetMute([MarshalAs(UnmanagedType.Bool)] out bool pbMute);
  }

  private static IAudioEndpointVolume GetEndpoint() {
    var enumerator = (IMMDeviceEnumerator)(new MMDeviceEnumerator());
    IMMDevice device;
    Marshal.ThrowExceptionForHR(enumerator.GetDefaultAudioEndpoint(0, 1, out device));
    Guid iid = typeof(IAudioEndpointVolume).GUID;
    object obj;
    Marshal.ThrowExceptionForHR(device.Activate(ref iid, 23, IntPtr.Zero, out obj));
    return (IAudioEndpointVolume)obj;
  }

  public static int GetVolume() {
    float scalar;
    Marshal.ThrowExceptionForHR(GetEndpoint().GetMasterVolumeLevelScalar(out scalar));
    return (int)Math.Round(scalar * 100.0);
  }

  public static void SetVolume(int percent) {
    if (percent < 0) percent = 0;
    if (percent > 100) percent = 100;
    Guid ctx = Guid.Empty;
    Marshal.ThrowExceptionForHR(GetEndpoint().SetMasterVolumeLevelScalar(percent / 100.0f, ref ctx));
  }

  public static bool GetMute() {
    bool muted;
    Marshal.ThrowExceptionForHR(GetEndpoint().GetMute(out muted));
    return muted;
  }

  public static void SetMute(bool muted) {
    Guid ctx = Guid.Empty;
    Marshal.ThrowExceptionForHR(GetEndpoint().SetMute(muted, ref ctx));
  }
}
"@

function Initialize-CoreAudio {
  if ($script:CoreAudioAvailable) { return }
  try {
    Add-Type -TypeDefinition $coreAudioCode -ErrorAction Stop
    $script:CoreAudioAvailable = $true
  } catch {
    $script:CoreAudioError = $_.Exception.Message
  }
}
$script:CoreAudioAvailable = $false
$script:CoreAudioError = ''

function Get-GSMTCManager {
  try {
    Add-Type -AssemblyName System.Runtime.WindowsRuntime -ErrorAction Stop
    $script:AsTaskGeneric = ([System.WindowsRuntimeSystemExtensions].GetMethods() | Where-Object {
      $_.Name -eq 'AsTask' -and $_.GetParameters().Count -eq 1 -and $_.GetParameters()[0].ParameterType.Name -eq 'IAsyncOperation`1'
    })[0]
    [void][Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager, Windows.Media.Control, ContentType=WindowsRuntime]
    [void][Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties, Windows.Media.Control, ContentType=WindowsRuntime]
    $op = [Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager]::RequestAsync()
    $netTask = $script:AsTaskGeneric.MakeGenericMethod([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionManager]).Invoke($null, @($op))
    $completed = $netTask.Wait(4000)
    if (-not $completed) {
      throw [System.TimeoutException]::new('Windows media session manager request timed out.')
    }
    return $netTask.Result
  } catch {
    $cause = $_.Exception.GetBaseException()
    $hresult = ([int]$cause.HResult).ToString('X8')
    throw "GSMTC_MANAGER_UNAVAILABLE: Windows media session manager unavailable ($($cause.GetType().Name), HRESULT 0x$hresult)"
  }
}

function Await-WinRTGeneric($winRtOp, $resultType) {
  $netTask = $script:AsTaskGeneric.MakeGenericMethod($resultType).Invoke($null, @($winRtOp))
  if (-not $netTask.Wait(3000)) {
    throw 'GSMTC_ASYNC_OPERATION_TIMEOUT: Windows media operation did not complete in time.'
  }
  return $netTask.Result
}

function Read-MediaSessionInfo($session) {
  $appId = [string]$session.SourceAppUserModelId
  $status = "Unknown"
  try { $status = [string]$session.GetPlaybackInfo().PlaybackStatus } catch {}
  $title = ""
  $artist = ""
  $album = ""
  try {
    $props = Await-WinRTGeneric ($session.TryGetMediaPropertiesAsync()) ([Windows.Media.Control.GlobalSystemMediaTransportControlsSessionMediaProperties])
    if ($props) {
      $title = [string]$props.Title
      $artist = [string]$props.Artist
      $album = [string]$props.AlbumTitle
    }
  } catch {}
  return @{
    appId  = $appId
    status = $status
    title  = $title
    artist = $artist
    album  = $album
  }
}

function Get-AllMediaSessions {
  $mgr = Get-GSMTCManager
  if (-not $mgr) { return @() }
  $list = New-Object System.Collections.ArrayList
  foreach ($s in ($mgr.GetSessions())) {
    [void]$list.Add((Read-MediaSessionInfo $s))
  }
  return @($list)
}

function Invoke-GSMTCAction($opName, $appFilter) {
  $mgr = Get-GSMTCManager
  if (-not $mgr) { throw "GSMTC session manager unavailable" }
  $target = $null
  $sessions = @($mgr.GetSessions())
  if ($appFilter) {
    $esc = [regex]::Escape($appFilter)
    $target = $sessions | Where-Object { $_.SourceAppUserModelId -match "(?i)$esc" } | Select-Object -First 1
  }
  if (-not $target) {
    $target = $mgr.GetCurrentSession()
  }
  if (-not $target -and $sessions.Count -gt 0) {
    $target = $sessions[0]
  }
  if (-not $target) {
    return $null
  }
  $asyncOp = $null
  switch ($opName) {
    'play'     { $asyncOp = $target.TryPlayAsync() }
    'pause'    { $asyncOp = $target.TryPauseAsync() }
    'toggle'   { $asyncOp = $target.TryTogglePlayPauseAsync() }
    'stop'     { $asyncOp = $target.TryStopAsync() }
    'next'     { $asyncOp = $target.TrySkipNextAsync() }
    'previous' { $asyncOp = $target.TrySkipPreviousAsync() }
  }
  if ($asyncOp) {
    [void](Await-WinRTGeneric $asyncOp ([bool]))
    Start-Sleep -Milliseconds 180
  }
  return Read-MediaSessionInfo $target
}

function Pause-AllPlayingGSMTC($exceptFilter) {
  $mgr = Get-GSMTCManager
  if (-not $mgr) { return 0 }
  $paused = 0
  foreach ($s in ($mgr.GetSessions())) {
    try {
      if ($exceptFilter -and $s.SourceAppUserModelId -match "(?i)$([regex]::Escape($exceptFilter))") { continue }
      $st = [string]$s.GetPlaybackInfo().PlaybackStatus
      if ($st -eq 'Playing') {
        [void](Await-WinRTGeneric ($s.TryPauseAsync()) ([bool]))
        $paused++
      }
    } catch {}
  }
  return $paused
}

try {
  switch ($Action.ToLowerInvariant()) {
    'volume_get' {
      Initialize-CoreAudio
      if (-not $script:CoreAudioAvailable) { throw "CoreAudio unavailable: $script:CoreAudioError" }
      $script:Response.volume = [LisaCoreAudio]::GetVolume()
      $script:Response.muted = [LisaCoreAudio]::GetMute()
    }
    'volume_set' {
      Initialize-CoreAudio
      if (-not $script:CoreAudioAvailable) { throw "CoreAudio unavailable: $script:CoreAudioError" }
      $lvl = [int](Get-Param 'level' 50)
      [LisaCoreAudio]::SetVolume($lvl)
      if ($lvl -gt 0) { [LisaCoreAudio]::SetMute($false) }
      $script:Response.volume = [LisaCoreAudio]::GetVolume()
      $script:Response.muted = [LisaCoreAudio]::GetMute()
    }
    'volume_step' {
      Initialize-CoreAudio
      if (-not $script:CoreAudioAvailable) { throw "CoreAudio unavailable: $script:CoreAudioError" }
      $delta = [int](Get-Param 'delta' 10)
      $cur = [LisaCoreAudio]::GetVolume()
      $next = [Math]::Max(0, [Math]::Min(100, $cur + $delta))
      [LisaCoreAudio]::SetVolume($next)
      if ($next -gt 0 -and $delta -gt 0) { [LisaCoreAudio]::SetMute($false) }
      $script:Response.volume = [LisaCoreAudio]::GetVolume()
      $script:Response.muted = [LisaCoreAudio]::GetMute()
    }
    'volume_mute' {
      Initialize-CoreAudio
      if (-not $script:CoreAudioAvailable) { throw "CoreAudio unavailable: $script:CoreAudioError" }
      $m = [bool](Get-Param 'muted' $true)
      [LisaCoreAudio]::SetMute($m)
      $script:Response.volume = [LisaCoreAudio]::GetVolume()
      $script:Response.muted = [LisaCoreAudio]::GetMute()
    }
    'sessions' {
      try {
        $script:Response.sessions = @(Get-AllMediaSessions)
        $script:Response.sessionsKnown = $true
      } catch {
        $script:Response.sessions = @()
        $script:Response.sessionsKnown = $false
        $script:Response.mediaError = $_.Exception.Message
      }
      Initialize-CoreAudio
      if ($script:CoreAudioAvailable) {
        try {
          $script:Response.volume = [LisaCoreAudio]::GetVolume()
          $script:Response.muted = [LisaCoreAudio]::GetMute()
        } catch {
          $script:Response.audioError = 'Windows audio endpoint state readback failed.'
        }
      } else {
        $script:Response.audioError = 'Windows CoreAudio initialization failed.'
      }
    }
    'gsmtc_control' {
      $op = [string](Get-Param 'op' 'toggle')
      $appFilter = [string](Get-Param 'app')
      try {
        $res = Invoke-GSMTCAction $op $appFilter
      } catch {
        if ($_.Exception.Message.StartsWith('GSMTC_MANAGER_UNAVAILABLE:')) {
          $script:Response.mediaError = $_.Exception.Message
          $res = $null
        } else {
          throw
        }
      }
      if ($null -eq $res) {
        # Fallback to hardware media key when no active GSMTC session is registered
        Add-Type -AssemblyName System.Windows.Forms
        $w = New-Object -ComObject WScript.Shell
        switch ($op) {
          'play'     { $w.SendKeys([char]179) }
          'pause'    { $w.SendKeys([char]179) }
          'toggle'   { $w.SendKeys([char]179) }
          'stop'     { $w.SendKeys([char]178) }
          'next'     { $w.SendKeys([char]176) }
          'previous' { $w.SendKeys([char]177) }
        }
        $script:Response.fallback = $true
        try {
          $script:Response.sessions = @(Get-AllMediaSessions)
          $script:Response.sessionsKnown = $true
        } catch {
          $script:Response.sessions = @()
          $script:Response.sessionsKnown = $false
          if (-not $script:Response.mediaError) {
            $script:Response.mediaError = 'Windows media session state could not be read after the fallback command.'
          }
        }
      } else {
        $script:Response.session = $res
      }
    }
    'pause_others' {
      $except = [string](Get-Param 'except')
      $script:Response.paused = Pause-AllPlayingGSMTC $except
    }
    default { throw "unsupported media action: $Action" }
  }
} catch {
  $script:Response = @{ ok = $false; error = $_.Exception.Message }
}

Write-Response
