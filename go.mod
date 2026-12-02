module github.com/itsnotyoutoday/wpmu

go 1.24

require (
	github.com/coder/websocket v1.8.15
	github.com/itsnotyoutoday/cmcp/sdks/go v0.0.3
	github.com/itsnotyoutoday/gtfparser v0.0.13
	github.com/itsnotyoutoday/waypointmu v0.0.0
	golang.org/x/image v0.24.0
	golang.org/x/sys v0.31.0
	golang.org/x/term v0.30.0
)

require golang.org/x/crypto v0.33.0 // indirect

replace github.com/itsnotyoutoday/waypointmu => ../waypointmu
