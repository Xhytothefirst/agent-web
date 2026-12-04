package model

type ModelOutput struct {
	TaskId      *int64  `json:"task_id"`
	Summary     string  `json:"summary"`
	Result      bool    `json:"result"`
	Finish_at   string  `json:"finish_at"`
	Error       *string `json:"error"`
	Target_file string  `json:"target_file"`
}
