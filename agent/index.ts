import { Server, ServerCredentials } from "@grpc/grpc-js";
import { startTask, type ModelOutput } from "./codex.js";
import { AgentCallerService, type AgentCallerServer } from "./gen/protos/call_agent.js";

async function main() {


    const agentCaller: AgentCallerServer = {
        async startTask(call,callback){
            const taskId = call.request.taskId
            const workspace = call.request.workspace
            startTask("golang发展史,把回答写到md文件中",taskId, workspace)
            .catch((err: unknown) => {
                console.error(err);
        
            })
            // const resp = {result:true,summary:"zongjie",target_file:"test"}

            callback(null, {
                result: true,
                message: "test",
                targetFile: "user"
            })
        }
    }

    const server = new Server();
    server.addService(AgentCallerService, agentCaller);

    server.bindAsync(
        "0.0.0.0:50051",
        ServerCredentials.createInsecure(),
        (err, port) => {
            if (err) {
                console.error("服务启动失败:", err);
                return;
            }
            console.log(`Node.js gRPC 服务端已启动，监听端口 ${port}`);
        }
    );

}

main()
