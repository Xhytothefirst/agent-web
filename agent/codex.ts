import { Codex } from "@openai/codex-sdk"
import z from "zod";
import fs from "node:fs";
import path from "node:path";


const ModelOutputSchema = z.object({
    result: z.boolean(),
    summary: z.string(),
    finish_at: z.string(),
    error: z.string().optional(),
    target_file: z.string()
});

// 2. 自动推导 TS 类型（无需重复写 interface）
type ModelOutput = z.infer<typeof ModelOutputSchema>;

const codex = new Codex({
    codexPathOverride: "/Users/xray/.local/bin/codex"
})

const filePath = path.resolve(import.meta.dirname, '../model_scheme.json')
const schema = JSON.parse(fs.readFileSync(filePath, 'utf-8'))

async function startTask(prompt: string, workspace: string): Promise<ModelOutput> {

    const thread = codex.startThread({
        workingDirectory: workspace,
        sandboxMode: "workspace-write",
        approvalPolicy: "never",
        model: "deepseek/deepseek-flash"
    })

    const result = await thread.run(prompt, {
        outputSchema: schema
    })

    const output: ModelOutput = ModelOutputSchema.parse(JSON.parse(result.finalResponse))

    return output
}

export type { ModelOutput }
export { startTask }