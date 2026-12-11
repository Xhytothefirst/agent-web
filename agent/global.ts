import axios from "axios";
import {type LoggerOptions, pino} from "pino";
import {homedir} from "node:os";
import {join} from "node:path";

const api = axios.create({
    baseURL: "http://localhost:1323",
    timeout: 5000,
    headers: { 'Content-Type': 'application/json' }
})

const logger = pino({
    timestamp: pino.stdTimeFunctions.isoTime,
    transport: {
        targets: [
            // 1. 写入指定日志文件
            {
                target: 'pino/file',
                options: {
                    destination: join(homedir(),"agent_data", "agent.log"),
                    mkdir: true, // 目录不存在时自动创建
                },
            },
            // 2. 同时输出到终端（1 代表 stdout，2 代表 stderr）
            {
                target: 'pino/file',
                options: { destination: 1 },
            },
        ],
    },
})


export interface LogData {
    msg:string
    data:any
    err:any
}

export {api, logger}