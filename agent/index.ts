#!/usr/bin/env node
import { Server, ServerCredentials } from "@grpc/grpc-js";
import { startTask, type ModelOutput } from "./codex.js";
import {AgentCallerService, type AgentCallerServer, AgentReq} from "./gen/protos/call_agent.js";
import {api, type LogData, logger} from "./global.js";

async function main() {


    const agentCaller: AgentCallerServer = {
        async startTask(call,callback){
            startTask(call.request)
            .catch(async (err: unknown) => {
                logger.error({msg:"agent任务执行失败",err:err} as LogData)

                console.error(err);
                // 失败回调：只释放设备锁，不改变任务状态
                try {
                    await api.post("/internal/device-release", { taskId: call.request.taskId })
                } catch (releaseErr) {
                    logger.error({msg:"设备锁释放回调失败",err:releaseErr} as LogData)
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
                logger.error({msg:"服务启动失败",err:err} as LogData)
                return;
            }
            logger.info({msg:"Node.js gRPC 服务端已启动，监听端口"+port} as LogData)
        }
    );

}

main()
