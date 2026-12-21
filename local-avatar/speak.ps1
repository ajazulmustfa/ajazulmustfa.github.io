param(
    [Parameter(Mandatory=$true)][string]$InputPath,
    [Parameter(Mandatory=$true)][string]$OutputPath
)
$ErrorActionPreference = 'Stop'
Add-Type -AssemblyName System.Speech
$request = Get-Content -LiteralPath $InputPath -Raw -Encoding UTF8 | ConvertFrom-Json
$synth = New-Object System.Speech.Synthesis.SpeechSynthesizer
try {
    $language = $request.language.Split('-')[0]
    $voices = @($synth.GetInstalledVoices() | Where-Object {
        $_.Enabled -and $_.VoiceInfo.Culture.TwoLetterISOLanguageName -eq $language
    })
    if ($voices.Count -eq 0) { throw "No compatible installed Windows desktop speech voice." }
    $preferred = @($voices | Where-Object { $_.VoiceInfo.Gender -eq 'Female' -and $_.VoiceInfo.Culture.Name -eq $request.language })
    if ($preferred.Count -eq 0) { $preferred = @($voices | Where-Object { $_.VoiceInfo.Gender -eq 'Female' }) }
    if ($preferred.Count -eq 0) { $preferred = $voices }
    $synth.SelectVoice($preferred[0].VoiceInfo.Name)
    $synth.SetOutputToWaveFile($OutputPath)
    $synth.Speak([string]$request.text)
    $synth.SetOutputToNull()
} finally {
    $synth.Dispose()
}
