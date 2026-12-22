module samnet/gogs

go 1.24.7

require (
	gopkg.in/yaml.v3 v3.0.1
	samnet v0.0.0
)

require (
	github.com/dustin/go-humanize v1.0.1 // indirect
	github.com/google/uuid v1.6.0 // indirect
	github.com/mattn/go-isatty v0.0.20 // indirect
	github.com/ncruces/go-strftime v0.1.9 // indirect
	github.com/remyoudompheng/bigfft v0.0.0-20230129092748-24d4a6f8daec // indirect
	github.com/yuin/gopher-lua v1.1.2 // indirect
	golang.org/x/sys v0.22.0 // indirect
	modernc.org/libc v1.55.3 // indirect
	modernc.org/mathutil v1.6.0 // indirect
	modernc.org/memory v1.8.0 // indirect
	modernc.org/sqlite v1.34.5 // indirect
)

// gogs uses the shared packages of net_v2 (gnet, uproto, gsproto, gamedata,
// gsbot; ctrl / gate / store in the tests). Its import path is under samnet/,
// so Go allows the samnet/internal/... imports.
replace samnet => ../net_v2
