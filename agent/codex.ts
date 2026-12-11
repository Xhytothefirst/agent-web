import { Codex } from "@openai/codex-sdk"
import z from "zod";
import fs, { rmdir, rmdirSync } from "node:fs";
import path from "node:path";
import {api, type LogData, logger} from "./global.js";
import type {AgentReq} from "./gen/protos/call_agent.js";


const ModelOutputSchema = z.object({
    result: z.boolean(),
    summary: z.string(),
    finish_at: z.string(),
    error: z.string().nullish(),
    target_file: z.string(),
    workspace: z.string().nullish(),
    task_id: z.number().nullish()
});

// 2. 自动推导 TS 类型（无需重复写 interface）
type ModelOutput = z.infer<typeof ModelOutputSchema>;

const CodexTaskSchema=z.object({
    isFinished: z.boolean(),
    windowStart: z.number(),
    windowEnd: z.number(),
    total: z.number(),
    threadId: z.string().nullish(),
    get modelOutput(){
        return ModelOutputSchema
    },
})

type CodexTask = z.infer<typeof CodexTaskSchema>;

// createTaskCodex 每任务创建独立 Codex 实例，经 env 注入 DEWU_SERIAL。
// SDK 给定 env 后不继承 process.env，必须完整展开（过滤 undefined）；
// 不改共享 process.env，避免并发任务串号。serial 为空则不注入（防御性旧行为）。
function createTaskCodex(serial: string): Codex {
    if (!serial) {
        return new Codex({})
    }
    const env: Record<string, string> = {}
    for (const [key, value] of Object.entries(process.env)) {
        if (value !== undefined) env[key] = value
    }
    env.DEWU_SERIAL = serial
    return new Codex({ env })
}

const filePath = path.resolve(import.meta.dirname, 'model_schema.json')
const schema = JSON.parse(fs.readFileSync(filePath, 'utf-8'))

const batch = 50

async function startTask(agentReq: AgentReq): Promise<void> {

    const codex = createTaskCodex(agentReq.serial)

    for (let start: number = 1; start < agentReq.quantity; start+=batch) {
        let end: number = start + batch - 1;
        end = end < agentReq.quantity ? end : agentReq.quantity;
        const thread = codex.startThread({
            workingDirectory: agentReq.workspace,
            sandboxMode: "danger-full-access",
            approvalPolicy: "never",
            model: agentReq.model,
            skipGitRepoCheck: true
        })

        const prompt = "使用dewu-profit-compare skill,抓取数据,窗口是"+start+","+end+";完成后按 outputSchema 返回 JSON。"
        logger.info({msg:"agent开始执行任务"} as LogData)
        const result = await thread.run(prompt, {
            outputSchema: schema
        })

        const output: ModelOutput = ModelOutputSchema.parse(JSON.parse(result.finalResponse))

        output.task_id = agentReq.taskId
        output.workspace = agentReq.workspace
        logger.info({msg:"agent结束任务",data:output}as LogData)

        const codexTask: CodexTask = CodexTaskSchema.parse({
            isFinished: false,
            windowStart: start,
            windowEnd: end,
            total: agentReq.quantity,
            threadId: thread.id,
            modelOutput: output
        });

        const resp = await api.post("/internal/agent-result", codexTask)
        logger.info({msg:"回调结果",data:resp.status}as LogData)
    }

    //完成数据抓取,开始导出结果（钉死 repo 脚本路径，禁止重写脚本与额外考据，压缩导出 turn 耗时）
    const prompt = `导出利润Excel：直接使用现有脚本与工具，不要重写或新建脚本，不要做额外的尺码归一化研究。完成后按 outputSchema 返回 JSON。`
    const thread = codex.startThread({
        workingDirectory: agentReq.workspace,
        sandboxMode: "danger-full-access",
        approvalPolicy: "never",
        model: agentReq.model,
        skipGitRepoCheck: true
    })
    logger.info({msg:"agent开始执行最后一个步骤"}as LogData)
    const result = await thread.run(prompt, {
        outputSchema: schema
    })
    const output: ModelOutput = ModelOutputSchema.parse(JSON.parse(result.finalResponse))
    output.task_id = agentReq.taskId
    output.workspace = agentReq.workspace
    const codexTask: CodexTask = CodexTaskSchema.parse({
        isFinished: true,
        windowStart: 0,
        windowEnd: agentReq.quantity,
        total: agentReq.quantity,
        threadId: thread.id,
        modelOutput: output
    });
    logger.info({msg:"agent结束任务",data:output}as LogData)

    const resp = await api.post("/internal/agent-result", codexTask)
    logger.info({msg:"回调结果",data:resp.status}as LogData)
}

export type { ModelOutput }
export { startTask, createTaskCodex }