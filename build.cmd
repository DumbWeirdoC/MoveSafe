@echo off
setlocal
cd /d "%~dp0"
go test ./... || exit /b 1
go build -trimpath -buildvcs=false -ldflags="-s -w" -o MoveSafe.exe . || exit /b 1
echo Built MoveSafe.exe
