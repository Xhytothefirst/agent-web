package model

type ModelOutput struct {
	TaskId      *int64  `json:"task_id"`
	Summary     string  `json:"summary"`
	Result      bool    `json:"result"`
	Finish_at   string  `json:"finish_at"`
	Error       *string `json:"error"`
	Target_file string  `json:"target_file"`
	Workspace   string  `json:"workspace"`
}

type CodexTask struct {
	IsFinished  bool        `json:"isFinished,omitempty"`
	WindowStart uint        `json:"windowStart,omitempty"`
	WindowEnd   uint        `json:"windowEnd,omitempty"`
	ThreadId    string      `json:"threadId,omitempty"`
	Total       uint        `json:"total,omitempty"`
	ModelOutput ModelOutput `json:"modelOutput,omitempty"`
}
