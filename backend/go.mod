module hermes

go 1.27.4

require (
	github.com/disintegration/imaging v1.6.2
	github.com/nwaples/rardecode/v2 v2.4.5
	golang.org/x/crypto v0.61.0
	golang.org/x/image v0.45.0
	golang.org/x/sys v0.51.0
	modernc.org/sqlite v1.64.0
)

require (
	github.com/dustin/go-humanize v1.1.0 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.24 // indirect
	github.com/ncruces/go-strftime v1.1.0 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	modernc.org/libc v1.80.1 // indirect
	modernc.org/mathutil v1.7.1 // indirect
	modernc.org/memory v1.12.1 // indirect
)

replace github.com/nwaples/rardecode/v2 => ./third_party/rardecode

replace github.com/disintegration/imaging => ./third_party/imaging
