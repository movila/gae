package main

import (
	"fmt"
	"os"

	"github.com/movila/gae/internal/taskcontract"
)

func reportTaskContext(name, root, head, taskID string) {
	if name == "-" {
		taskcontract.WriteReport(os.Stdout, os.Stdin, root, head, taskID)
		return
	}
	file, err := os.Open(name)
	if err != nil {
		fmt.Println("Task contract unverified (could not open snapshot)")
		return
	}
	defer file.Close()
	taskcontract.WriteReport(os.Stdout, file, root, head, taskID)
}
