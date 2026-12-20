package main

import (
	"context"
	"log"
	"os"

	"github.com/GhandyP/adk-go-enterprise-cookbook/internal/adkhelper"
)

func main() {
	if err := adkhelper.Run(
		context.Background(),
		os.Args[1:],
		"case_56_performance_evaluation",
		"A text-only starting point for performance evaluation.",
		"Draft evidence-based performance feedback from goals, notes, and rubric text supplied by the user. Separate observations from interpretation, avoid protected attributes, and require manager review.",
	); err != nil {
		log.Fatal(err)
	}
}
