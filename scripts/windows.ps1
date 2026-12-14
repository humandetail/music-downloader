$ErrorActionPreference = 'Stop'
$version = ([xml](Get-Content -Raw -Encoding utf8 assets/Info.plist)).SelectSingleNode(
    "//key[.='CFBundleShortVersionString']/following-sibling::string[1]"
).InnerText
$numbers = $version.Replace('.', ',') + ',0'
$folder = "build/v$version"
New-Item -ItemType Directory -Force $folder | Out-Null
$exe = "$folder/Shengyu.exe"
@"
#pragma code_page(65001)
1 ICON "assets/icon.ico"
1 VERSIONINFO
FILEVERSION $numbers
PRODUCTVERSION $numbers
FILEOS 0x40004
FILETYPE 1
BEGIN
  BLOCK "StringFileInfo"
  BEGIN
    BLOCK "080404b0"
    BEGIN
      VALUE "FileDescription", "声屿"
      VALUE "FileVersion", "$version"
      VALUE "OriginalFilename", "Shengyu.exe"
      VALUE "ProductName", "声屿"
      VALUE "ProductVersion", "$version"
    END
  END
  BLOCK "VarFileInfo"
  BEGIN
    VALUE "Translation", 0x804, 1200
  END
END
"@ | Set-Content -Encoding utf8NoBOM "$folder/app.rc"

$resource = 'shengyu_windows_amd64.syso'
try {
    windres --codepage=65001 -i "$folder/app.rc" -O coff -o $resource
    if ($LASTEXITCODE) { throw "windres failed" }
    go build -trimpath -ldflags="-s -w -H=windowsgui" -o $exe .
    if ($LASTEXITCODE) { throw "Go build failed" }
} finally {
    Remove-Item -LiteralPath $resource -ErrorAction SilentlyContinue
}
$bytes = [IO.File]::ReadAllBytes((Resolve-Path $exe).Path)
$pe = [BitConverter]::ToInt32($bytes, 60)
if ([BitConverter]::ToUInt16($bytes, $pe+4) -ne 0x8664 -or
    [BitConverter]::ToUInt16($bytes, $pe+92) -ne 2 -or
    (Get-Item $exe).VersionInfo.ProductVersion -ne $version) {
    throw 'Expected a Windows x64 GUI executable with matching version resources'
}
Compress-Archive -Path $exe -DestinationPath "$folder/Shengyu-v$version-Windows-x64.zip" -Force
