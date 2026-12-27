package onboard

// Error is a workbook or plan failure with a stable code (e.g. "invalid_workbook").
type Error struct {
	Code    string
	Message string
}

func (e *Error) Error() string { return e.Message }
