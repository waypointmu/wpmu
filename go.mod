module github.com/waypointmu/wpmu

go 1.27

require (
	github.com/modelcontextprotocol/go-sdk v1.9.0
	github.com/waypointmu/cmcp/sdks/go v0.0.4
	github.com/waypointmu/gmcpkg v0.0.0
	github.com/waypointmu/gtfparser v0.0.22
	github.com/waypointmu/waypointmu v0.0.82
	github.com/waypointmu/waypointmu/help v0.0.29
	golang.org/x/image v0.48.0
	golang.org/x/sys v0.50.0
	golang.org/x/term v0.48.0
)

require (
	github.com/coder/websocket v1.8.15 // indirect
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/jsonschema-go v0.4.3 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/klauspost/compress v1.20.5 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/segmentio/asm v1.1.3 // indirect
	github.com/segmentio/encoding v0.5.4 // indirect
	github.com/waypointmu/go-pcre v0.1.0 // indirect
	github.com/waypointmu/gopher-lua v1.1.3-0.20261205141719-200c4347cf5c // indirect
	github.com/yosida95/uritemplate/v3 v3.0.2 // indirect
	golang.org/x/crypto v0.59.0 // indirect
	golang.org/x/oauth2 v0.35.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/text v0.44.0 // indirect
	golang.org/x/time v0.15.0 // indirect
	modernc.org/libc v1.83.0 // indirect
	modernc.org/libquickjs v0.16.0 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.13.1 // indirect
	modernc.org/quickjs v0.28.0 // indirect
	modernc.org/sqlite v1.64.0 // indirect
)

// This branch builds against the checkouts beside it: gmcpkg is private and not published, and
// the engine's change to it is not released. Do not push the branch while these lines are here.
replace (
	github.com/waypointmu/gmcpkg => ../gmcpkg
	github.com/waypointmu/waypointmu => ../waypointmu
)
