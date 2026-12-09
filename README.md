### 前置条件
    工作目录需要加到codex信任名单

    使用第三方管理模型的工具，比如magpie(非必须)

    开发环境 golang,nodejs,pnpm,mise

    /skills下的skill需要迁移到Codex Agent可以识别的位置

    redis，mysql

### 构建与分发

    一条命令产出内嵌 web UI 的双平台可执行文件：

       ./scripts/build.sh

    产物：dist/agent-web-linux-amd64 与 dist/agent-web-windows-amd64.exe
    dist/ 同时包含 config.yaml，linux 产物可就地启动；Windows 取 exe + config.yaml 同目录部署
    流程：nuxt generate -> 拷贝静态产物到 server/webdist/public -> 交叉编译（CGO_ENABLED=0）
    构建机需 bash（Linux/macOS/WSL/Git Bash）；目标平台与构建机无关，新增平台改脚本内矩阵即可

    部署约定：
    - 可执行文件与 config.yaml 放同一目录，并从该目录启动（服务读取 CWD 下的 ./config.yaml，缺失即退出）
    - MySQL、Redis、agent（Node + codex）为外部运行时依赖，不随 exe 打包，需另行就位
      agent 就位：pnpm --filter agent build 后 pnpm --filter agent start（加载 agent/dist/index.js），运行时需已安装 node_modules
    - 启动后访问 http://<host>:1323/ 即为任务看板，无需另行部署前端

### 任务看板

    访问 http://<host>:1323/：
    - 任务列表按创建时间倒序，每页 10 条，底部翻页；只有一页时不显示分页器
    - 初始加载与翻页会选中当前页第一条；创建任务成功后跳回第 1 页并选中新任务
    - 列表展示任务名、创建时间与状态；详情面板展示选中任务的状态与进度
    - 任务结束后可在详情面板下载结果文件

### SSE 事件

    GET /task/sse 的命名事件为 task，载荷中的 event 字段标识事件类型：
    - create：任务创建，前端刷新当前页列表
    - progress：抓取窗口进度回调，仅原地更新当前页内任务的状态与进度
    - finish：任务结束，仅原地更新当前页内任务的状态与进度

    页外任务的事件被忽略；断线重连后前端重取当前页，并补拉选中任务的进度

### 配置说明（config.yaml）

    除 model 外，MySQL/Redis 连接参数可手动配置，两段均为可选：

    mysql:
      host: 127.0.0.1      # 默认 127.0.0.1
      port: 3306           # 默认 3306
      user: root           # 默认 root
      password: "123456"   # 默认 123456（仅整段缺失时；见下方回退规则）
      database: agent      # 默认 agent

    redis:
      addr: localhost:6379 # 默认 localhost:6379
      password: ""         # 默认无密码
      db: 1                # 默认 1

    回退规则：
    - 整段缺失（或旧版仅含 model 的 config.yaml）→ 整套使用上述默认值，旧配置无需修改
    - 段存在时，host/port/user/database/addr/db 缺省逐项回退默认值
    - 段内 password 以写入值为准：漏写或写 "" 即空密码，不回退默认密码
    - charset=utf8mb4、parseTime=True、loc=Local 为程序固定的功能性参数，不可配置

    连接失败行为：
    - MySQL 不可达：启动报错并非零退出
    - Redis 不可达：不阻止启动，错误延迟到实际使用时暴露

### protoc生成命令

       protoc --go_out=server/pb --go_opt=paths=source_relative \
       --go-grpc_out=server/pb --go-grpc_opt=paths=source_relative \
       protos/call_agent.proto

       protoc --plugin=./agent/node_modules/.bin/protoc-gen-ts_proto \
       --ts_proto_out=./agent/gen \
       --ts_proto_opt=outputServices=grpc-js,esModuleInterop=true \
       protos/call_agent.proto