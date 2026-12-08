### 前置条件
    工作目录需要加到codex信任名单

    使用第三方管理模型的工具，比如magpie(非必须)

    开发环境 golang,nodejs,pnpm,mise

    /skills下的skill需要迁移到Codex Agent可以识别的位置

### protoc生成命令

       protoc --go_out=server/pb --go_opt=paths=source_relative \
       --go-grpc_out=server/pb --go-grpc_opt=paths=source_relative \
       protos/call_agent.proto

       protoc --plugin=./agent/node_modules/.bin/protoc-gen-ts_proto \
       --ts_proto_out=./agent/gen \
       --ts_proto_opt=outputServices=grpc-js,esModuleInterop=true \
       protos/call_agent.proto