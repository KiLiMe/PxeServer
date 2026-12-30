module pxeserv

go 1.27.3

require (
	github.com/kdomanski/iso9660 v0.4.0
	github.com/pin/tftp/v3 v3.2.0
	github.com/vivaui/viva v0.7.2-0.20261219014726-e46c6ecf8dc7
	golang.org/x/sys v0.50.0
)

require (
	github.com/dsnet/compress v0.0.0-20171208185109-cc9eb1d7ad76 // indirect
	github.com/ebitengine/purego v0.11.3 // indirect
	github.com/pelletier/go-toml/v2 v2.4.3 // indirect
	github.com/stretchr/testify v1.11.1 // indirect
	golang.org/x/net v0.62.0 // indirect
)

tool github.com/vivaui/viva/cmd/viva

replace github.com/vivaui/viva => github.com/KiLiMe/viva v0.0.0-20261230012805-1abf7e199c5e
