import { Codex } from "@openai/codex-sdk"
import z from "zod";
import fs, { rmdir, rmdirSync } from "node:fs";
import path from "node:path";
import api from "./global.js";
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

const codex = new Codex({
})

const filePath = path.resolve(import.meta.dirname, '../model_scheme.json')
const schema = JSON.parse(fs.readFileSync(filePath, 'utf-8'))

const batch = 5

async function startTask(agentReq: AgentReq): Promise<void> {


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

        const prompt = "使用dewu-profit-compare skill,抓取数据,窗口是"+start+","+end
        const result = await thread.run(prompt, {
            outputSchema: schema
        })

        const output: ModelOutput = ModelOutputSchema.parse(JSON.parse(result.finalResponse))

        output.task_id = agentReq.taskId
        output.workspace = agentReq.workspace
        console.log(output);

        const codexTask: CodexTask = CodexTaskSchema.parse({
            isFinished: end == agentReq.quantity,
            windowStart: start,
            windowEnd: end,
            total: agentReq.quantity,
            threadId: thread.id,
            modelOutput: output
        });

        const resp = await api.post("/internal/agent-result", codexTask)
        console.log("回调结果：" + resp.status);
    }



    // rmdirSync(workspace)
    // return output
}

export type { ModelOutput }
export { startTask }