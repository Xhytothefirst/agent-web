### 坑
工作目录需要加到codex信任名单

### protoc

**命令**

protoc --go_out=server/pb --go_opt=paths=source_relative \
       --go-grpc_out=server/pb --go-grpc_opt=paths=source_relative \
       protos/call_agent.proto

protoc --plugin=./node_modules/.bin/protoc-gen-ts_proto \
       --ts_proto_out=./agent/gen \
       --ts_proto_opt=outputServices=grpc-js,esModuleInterop=true \
       protos/call_agent.proto