module dingdong-mobile-range/test

go 1.26

require (
	dingdong-mobile-range/server v0.0.0
	github.com/gorilla/websocket v1.5.3
	google.golang.org/grpc v1.78.0
)

require (
	golang.org/x/net v0.47.0 // indirect
	golang.org/x/sys v0.38.0 // indirect
	golang.org/x/text v0.31.0 // indirect
	google.golang.org/genproto/googleapis/rpc v0.0.0-20251029180050-ab9386a59fda // indirect
	google.golang.org/protobuf v1.36.10 // indirect
)

replace dingdong-mobile-range/server => ../src/server
