# Windows build with the stock Android SDK, NDK, JDK and Go toolchain.
param(
    [string]$Sdk = $env:ANDROID_SDK_ROOT,
    [string]$Ndk = $env:ANDROID_NDK_HOME,
    [string]$Jdk = $env:JAVA_HOME,
    [string]$BuildTools = "36.1.0",
    [string]$KeyDir = "$env:USERPROFILE\.android\takt",
    [string]$Output = "$PSScriptRoot\..\outputs\Takt.apk",
    [switch]$TestBuild
)
$ErrorActionPreference = 'Stop'
if (!$Sdk) { $Sdk = $env:ANDROID_HOME }
$tools = Join-Path $Sdk "build-tools\$BuildTools"
$platform = Join-Path $Sdk "platforms\android-36\android.jar"
$clang = Join-Path $Ndk 'toolchains\llvm\prebuilt\windows-x86_64\bin\clang.exe'
$java = Join-Path $Jdk 'bin\java.exe'
$aapt = Join-Path $tools 'aapt2.exe'
foreach ($file in @($java,$platform,$aapt,$clang)) {
    if (!(Test-Path -LiteralPath $file)) { throw "Missing $file" }
}

function Assert-ToolSuccess([string]$tool) {
    if ($LASTEXITCODE -ne 0) { throw "$tool exited with code $LASTEXITCODE" }
}

$previous = @{}
foreach ($name in 'GOOS','GOARCH','CC','CGO_ENABLED','TAKT_KEY_PASSWORD') {
    $previous[$name] = [Environment]::GetEnvironmentVariable($name)
}
if ($TestBuild -and !$PSBoundParameters.ContainsKey('Output')) {
    $Output = "$PSScriptRoot\..\outputs\Takt-Test.apk"
}
$Output = [IO.Path]::GetFullPath($Output)
$KeyDir = [IO.Path]::GetFullPath($KeyDir)
$testKey = $null
Push-Location (Join-Path $PSScriptRoot '..')
try {
    $stage = Join-Path $PWD ('work\apk-' + [guid]::NewGuid().ToString('N').Substring(0,8))
    if ($TestBuild) { $KeyDir = Join-Path $stage 'test-signing' }
    foreach ($folder in @("$stage\classes","$stage\dex",$KeyDir,(Split-Path -Parent $Output))) {
        New-Item -ItemType Directory -Path $folder -Force | Out-Null
    }
    $env:GOOS='android'
    $env:CGO_ENABLED='1'
    $targets = @(
        @{ abi='arm64-v8a'; arch='arm64'; target='aarch64' },
        @{ abi='x86_64'; arch='amd64'; target='x86_64' }
    )
    foreach ($item in $targets) {
        $abi = $item.abi
        $env:GOARCH = $item.arch
        $env:CC = '"' + $clang + '" --target=' + $item.target + '-linux-android26'
        New-Item -ItemType Directory -Path "$stage\lib\$abi" | Out-Null
        go build -buildmode=c-shared -trimpath -ldflags '-s -w -extldflags=-Wl,-z,max-page-size=16384' -o "$stage\lib\$abi\libtakt.so" .
        Assert-ToolSuccess "Go $abi"
    }

    & $aapt compile --dir android\res -o "$stage\resources.zip"
    Assert-ToolSuccess 'aapt2 compile'
    $manifest = 'android\AndroidManifest.xml'
    if ($TestBuild) {
        # Keep test installs separate and leave the JNI class name unchanged.
        [xml]$xml = Get-Content -LiteralPath $manifest -Raw -Encoding UTF8
        $android = 'http://schemas.android.com/apk/res/android'
        $xml.manifest.package = 'de.rostbar.takt.ci'
        $null = $xml.manifest.application.SetAttribute('label', $android, 'Takt Test')
        $null = $xml.manifest.application.activity.SetAttribute('name', $android, 'de.rostbar.takt.MainActivity')
        $manifest = Join-Path $stage 'AndroidManifest.xml'
        $xml.Save($manifest)
    }
    & $aapt link -I $platform --manifest $manifest -A web -o "$stage\base.apk" "$stage\resources.zip"
    Assert-ToolSuccess 'aapt2 link'
    & "$Jdk\bin\javac.exe" -encoding UTF-8 -source 8 -target 8 -Xlint:-options -bootclasspath "$tools\core-lambda-stubs.jar;$platform" -d "$stage\classes" android\MainActivity.java
    Assert-ToolSuccess 'javac'
    & "$Jdk\bin\jar.exe" cf "$stage\classes.jar" -C "$stage\classes" .
    Assert-ToolSuccess 'jar'
    & $java -cp "$tools\lib\d8.jar" com.android.tools.r8.D8 --min-api 26 --lib $platform --output "$stage\dex" "$stage\classes.jar"
    Assert-ToolSuccess 'd8'
    & "$Jdk\bin\jar.exe" uf "$stage\base.apk" -C "$stage\dex" classes.dex -C $stage lib/arm64-v8a/libtakt.so -C $stage lib/x86_64/libtakt.so
    Assert-ToolSuccess 'packaging'
    & "$tools\zipalign.exe" -P 16 -f 4 "$stage\base.apk" "$stage\aligned.apk"
    Assert-ToolSuccess 'zipalign'

    # Keep one local signing identity for updates. The password file is
    # protected by Windows DPAPI for this Windows account.
    $key = Join-Path $KeyDir 'takt.p12'
    $password = Join-Path $KeyDir 'takt.dpapi'
    if (!$TestBuild -and (Test-Path -LiteralPath $key)) {
        $secure = Get-Content -LiteralPath $password -Raw | ForEach-Object { ConvertTo-SecureString $_.Trim() }
        $env:TAKT_KEY_PASSWORD = [Net.NetworkCredential]::new('', $secure).Password
    } else {
        $bytes = New-Object byte[] 32
        $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
        $rng.GetBytes($bytes)
        $rng.Dispose()
        $env:TAKT_KEY_PASSWORD = [Convert]::ToBase64String($bytes)
        if ($TestBuild) {
            $testKey = $key
        } else {
            ConvertTo-SecureString $env:TAKT_KEY_PASSWORD -AsPlainText -Force | ConvertFrom-SecureString | Set-Content -LiteralPath $password -Encoding ASCII
        }
        & "$Jdk\bin\keytool.exe" -genkeypair -storetype PKCS12 -keystore $key -storepass:env TAKT_KEY_PASSWORD -alias takt -keyalg RSA -keysize 3072 -dname 'CN=Takt Viewer' -validity 10000
        Assert-ToolSuccess 'keytool'
    }
    & $java -jar "$tools\lib\apksigner.jar" sign --ks $key --ks-key-alias takt --ks-pass env:TAKT_KEY_PASSWORD --v4-signing-enabled false --out "$stage\Takt.apk" "$stage\aligned.apk"
    Assert-ToolSuccess 'apksigner'
    & $java -jar "$tools\lib\apksigner.jar" verify --verbose "$stage\Takt.apk"
    Assert-ToolSuccess 'signature verification'
    & "$tools\zipalign.exe" -c -P 16 4 "$stage\Takt.apk"
    Assert-ToolSuccess 'alignment verification'
    Copy-Item -LiteralPath "$stage\Takt.apk" -Destination $Output -Force
    Write-Output $Output
} finally {
    foreach ($entry in $previous.GetEnumerator()) {
        [Environment]::SetEnvironmentVariable($entry.Key, $entry.Value)
    }
    Pop-Location
    if ($testKey -and (Test-Path -LiteralPath $testKey)) {
        Remove-Item -LiteralPath $testKey -Force
    }
}
