$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "1"

New-Item -ItemType Directory -Force bin | Out-Null

go build -trimpath -ldflags "-s -w -X main.version=dev" -o bin\ast-metrics-windows-amd64.exe .\cmd\ast-metrics
