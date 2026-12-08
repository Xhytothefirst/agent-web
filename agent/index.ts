import { Server, ServerCredentials } from "@grpc/grpc-js";
import { startTask, type ModelOutput } from "./codex.js";
import {AgentCallerService, type AgentCallerServer, AgentReq} from "./gen/protos/call_agent.js";
import api from "./global.js";

async function main() {


    const agentCaller: AgentCallerServer = {
        async startTask(call,callback){
            startTask(call.request)
            .catch(async (err: unknown) => {
                console.error(err);
                // 失败回调：只释放设备锁，不改变任务状态
                try {
                    await api.post("/internal/device-release", { taskId: call.request.taskId })
                } catch (releaseErr) {
                    console.error("设备锁释放回调失败:", releaseErr);
                }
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
