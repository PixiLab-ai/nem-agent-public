module github.com/PixiLab-ai/nem-agent/daemon

go 1.23.4

require (
	github.com/Microsoft/go-winio v0.6.2
	github.com/coder/websocket v1.8.15
	github.com/ebitengine/purego v0.9.1
	github.com/fsnotify/fsnotify v1.10.1
	github.com/godbus/dbus/v5 v5.2.2 // previously indirect, now used for the X11 search field
	github.com/jezek/xgb v1.3.1
	github.com/zalando/go-keyring v0.2.8
	golang.org/x/sys v0.27.0
)

require github.com/danieljoos/wincred v1.2.3 // indirect
