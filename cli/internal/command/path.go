package command

func readPath(raw string) (string, error) { return operationPath("GET", raw) }
