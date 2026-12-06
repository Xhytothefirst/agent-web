import { Server, ServerCredentials } from "@grpc/grpc-js";
import { startTask, type ModelOutput } from "./codex.js";
import {AgentCallerService, type AgentCallerServer, AgentReq} from "./gen/protos/call_agent.js";

async function main() {


    const agentCaller: AgentCallerServer = {
        async startTask(call,callback){
            startTask(call.request)
            .catch((err: unknown) => {
                console.error(err);
        
            })

            callback(null, {
                result: true,
                message: "test",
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
