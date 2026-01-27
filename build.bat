@echo off
setlocal

if not exist dist mkdir dist

echo Building for Windows (amd64)...
set GOOS=windows
set GOARCH=amd64
go build -o dist\tuk-tuk-windows-amd64.exe .

echo Building for Linux (amd64)...
set GOOS=linux
set GOARCH=amd64
go build -o dist\tuk-tuk-linux-amd64 .

echo Building for Linux (arm64)...
set GOOS=linux
set GOARCH=arm64
go build -o dist\tuk-tuk-linux-arm64 .

echo Done!
dir dist

endlocal
